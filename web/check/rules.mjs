// Isolated emulator only. Never run test writes against the production URL.
import {
  initializeTestEnvironment,
  assertFails,
  assertSucceeds,
} from "@firebase/rules-unit-testing";
import { readFile } from "node:fs/promises";
const env = await initializeTestEnvironment({
  projectId: "demo-1989",
  database: {
    host: "127.0.0.1",
    port: 9000,
    rules: await readFile(
      new URL("../../database.rules.json", import.meta.url),
      "utf8",
    ),
  },
});
try {
  const guest = env.unauthenticatedContext().database();
  const who = (id, claims = {}) =>
    env
      .authenticatedContext(id, {
        email: id + "@users.1989.invalid",
        firebase: { sign_in_provider: "password", identities: {} },
        ...claims,
      })
      .database();
  const owner = who("owner"),
    other = who("other"),
    buffer = who("buffer", { bufferAdmin: true });
  await env.withSecurityRulesDisabled(async (c) =>
    c
      .database()
      .ref()
      .set({
        catalog: { a: { title: "Live" } },
        announcements: { a: { body: "News" } },
        submissions: { owner: { mod: { status: "pending" } } },
        profiles: { owner: { username: "owner" } },
      }),
  );
  await assertSucceeds(guest.ref("catalog").once("value"));
  await assertSucceeds(guest.ref("announcements").once("value"));
  await assertFails(guest.ref("submissions").once("value"));
  await assertFails(other.ref("submissions/owner").once("value"));
  await assertSucceeds(owner.ref("submissions/owner").once("value"));
  await assertSucceeds(owner.ref("profiles/owner").once("value"));
  await assertFails(other.ref("profiles/owner").once("value"));
  await assertFails(
    owner.ref("submissions/owner/mod").set({ status: "approved" }),
  );
  await assertFails(who("buffer").ref("submissions").once("value"));
  await assertFails(
    who("someone", { bufferAdmin: true }).ref("submissions").once("value"),
  );
  await assertSucceeds(buffer.ref("submissions").once("value"));
  await assertFails(buffer.ref("catalog/a").set({ title: "Unreviewed" }));
  await assertFails(buffer.ref("private/lastNetwork").once("value"));
  await env.withSecurityRulesDisabled(async (c) =>
    c.database().ref("bans").set({ owner: true, buffer: true }),
  );
  await assertFails(owner.ref("submissions/owner").once("value"));
  await assertFails(buffer.ref("submissions").once("value"));
  await assertSucceeds(owner.ref("catalog").once("value"));
  console.log(
    "RTDB emulator: guest, creator, non-owner, staff role, ban and direct-write checks passed.",
  );
} finally {
  await env.cleanup();
}
