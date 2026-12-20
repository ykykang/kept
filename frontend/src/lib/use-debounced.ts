import { useEffect, useState } from 'react'

/** value, but only after it has stopped changing for delay ms (e.g. to avoid a request per keystroke). */
export function useDebounced<T>(value: T, delay = 300): T {
  const [v, setV] = useState(value)
  useEffect(() => {
    const id = setTimeout(() => setV(value), delay)
    return () => clearTimeout(id)
  }, [value, delay])
  return v
}
