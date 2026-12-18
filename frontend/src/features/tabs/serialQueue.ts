/**
 * Runs async jobs one at a time, in call order. A job starts only after the previous one settled, and a
 * rejection does not block the next job (the caller of the rejected job still sees the rejection).
 */
export function createSerialQueue(): <T>(fn: () => Promise<T>) => Promise<T> {
  let tail: Promise<unknown> = Promise.resolve()
  return <T,>(fn: () => Promise<T>) => {
    const run = tail.then(fn, fn)
    tail = run.then(() => undefined, () => undefined)
    return run
  }
}
