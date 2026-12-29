// The harness reads the same token from AZQR_E2E_TOKEN; httpapi requires at least 16 characters.
export const token = process.env.AZQR_E2E_TOKEN ?? 'e2e0123456789abcdef0123456789abc'
export const baseURL = process.env.AZQR_E2E_URL ?? 'http://127.0.0.1:4174'
