// Minimal JWS (Ed25519) license verifier for ui-lib (Node)
// Usage: node license_verifier.js <signedToken>

import { importJWK, jwtVerify } from 'jose'

const pubJwk = {
  // Replace with real public JWK (Ed25519)
}

async function verify(token) {
  if (!token) throw new Error('token required')
  const pub = await importJWK(pubJwk, 'EdDSA')
  const { payload } = await jwtVerify(token, pub)
  console.log('verified payload:', payload)
}

if (require.main === module) {
  verify(process.argv[2]).catch(e => { console.error(e); process.exit(1) })
}
