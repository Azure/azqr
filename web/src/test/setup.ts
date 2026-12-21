import '@testing-library/jest-dom/vitest'
import { afterEach } from 'vitest'
import { cleanup, configure } from '@testing-library/react'

// findBy*/waitFor default to 1s, which a loaded machine or CI runner can exceed.
configure({ asyncUtilTimeout: 5000 })

// Vitest runs without globals, so Testing Library cannot register its automatic cleanup.
afterEach(() => cleanup())
