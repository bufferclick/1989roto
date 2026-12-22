import { initializeApp } from "firebase/app";
import {
  getAuth,
  setPersistence,
  browserLocalPersistence,
  onIdTokenChanged,
  createUserWithEmailAndPassword,
  signInWithEmailAndPassword,
  signOut,
} from "firebase/auth";
import { getFunctions, httpsCallable } from "firebase/functions";
import { getDatabase, ref, get } from "firebase/database";
import { validHandle } from "./catalog.js";

let app, auth, functions, db;
export async function connect(config, changed, onError) {
  app = initializeApp(config);
  auth = getAuth(app);
  db = getDatabase(app);
  functions = getFunctions(app, "europe-west1");
  await setPersistence(auth, browserLocalPersistence);
  let serial = 0;
  onIdTokenChanged(
    auth,
    async (user) => {
      const key = ++serial;
      if (!user) {
        changed(null);
        return;
      }
      try {
        const token = await user.getIdTokenResult();
        if (serial !== key) return;
        const handle = user.email?.split("@")[0];
        if (
          !validHandle(handle) ||
          user.email !== handle + "@users.1989.invalid"
        ) {
          await signOut(auth);
          return;
        }
        changed({
          uid: user.uid,
          handle,
          admin:
            handle === "buffer" &&
            token.claims.bufferAdmin === true &&
            token.signInProvider === "password",
        });
      } catch {
        if (serial === key) {
          changed(null);
          onError();
        }
      }
    },
    onError,
  );
}
export async function enter(handle, password, create) {
  handle = handle.trim().toLowerCase().replace(/^@/, "");
  if (!validHandle(handle))
    throw Error(
      "Use 3–24 lowercase letters, numbers or underscores, starting with a letter.",
    );
  if (create && handle === "buffer") throw Error("That username is reserved.");
  // Firebase Auth, not the Realtime Database, receives the password.
  const credential = await (
    create ? createUserWithEmailAndPassword : signInWithEmailAndPassword
  )(auth, handle + "@users.1989.invalid", password);
  try {
    await call("syncProfile", {});
  } catch (e) {
    if (auth.currentUser?.uid === credential.user.uid) await signOut(auth);
    throw e;
  }
}
export const leave = () => signOut(auth);
export const call = async (name, data) =>
  (await httpsCallable(functions, name)(data)).data;
export const mine = async () =>
  (await get(ref(db, `submissions/${auth.currentUser.uid}`))).val() ?? {};
export const queue = async () =>
  (await get(ref(db, "submissions"))).val() ?? {};
