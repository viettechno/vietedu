const setting = (name: string, fallback: string) => (process.env[name] || fallback).replace(/\/$/, '')

// The defaults are the ports of `make test-stack-up`.
export const webURL = setting('E2E_WEB_URL', 'http://127.0.0.1:18101')
export const apiURL = setting('E2E_API_URL', 'http://127.0.0.1:18100')
export const opsURL = setting('E2E_OPS_URL', 'http://127.0.0.1:18104')
export const mailpitURL = setting('E2E_MAILPIT_URL', 'http://127.0.0.1:18102')
/** The command that whoever runs the server uses; the email and the name are added to it. */
export const createAdmin = process.env.E2E_CREATE_ADMIN ?? ''
