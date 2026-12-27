// What the app needs to open with no network: who is signed in and their libraries. No token and
// nothing that grants access: the server still decides everything once it can be reached.
const prefix = "biblisann.offline.";

export function remember(name: "user" | "libraries", value: unknown) {
  localStorage.setItem(prefix + name, JSON.stringify(value));
}

export function recall<T>(name: "user" | "libraries"): T | null {
  try {
    return JSON.parse(localStorage.getItem(prefix + name) ?? "null") as T | null;
  } catch {
    return null;
  }
}

export function forgetRemembered() {
  localStorage.removeItem(`${prefix}user`);
  localStorage.removeItem(`${prefix}libraries`);
}
