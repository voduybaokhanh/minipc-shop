// Browser storage can be missing or throw (private mode, blocked site data), so every access is guarded.
function makeStore(getBackend) {
  return {
    get(key, fallback = null) {
      try {
        const raw = getBackend().getItem(`mps.${key}`);
        return raw == null ? fallback : JSON.parse(raw);
      } catch {
        return fallback;
      }
    },
    set(key, value) {
      try {
        getBackend().setItem(`mps.${key}`, JSON.stringify(value));
      } catch {
        // Persistence is a convenience only; the app keeps working from memory.
      }
    },
    remove(key) {
      try {
        getBackend().removeItem(`mps.${key}`);
      } catch {
        // see set()
      }
    },
  };
}

export const local = makeStore(() => localStorage);
export const session = makeStore(() => sessionStorage);
