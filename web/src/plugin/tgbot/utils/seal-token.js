import nacl from 'tweetnacl'

// 每次保存使用独立密钥对和随机 nonce，明文不会进入请求拦截器。
export function sealToken(token, publicKey) {
  const recipient = Uint8Array.from(atob(publicKey), (char) =>
    char.charCodeAt(0)
  )
  const ephemeral = nacl.box.keyPair()
  const nonce = nacl.randomBytes(nacl.box.nonceLength)
  const bytes = new TextEncoder().encode(token)
  try {
    const box = nacl.box(bytes, nonce, recipient, ephemeral.secretKey)
    return btoa(String.fromCharCode(...ephemeral.publicKey, ...nonce, ...box))
  } finally {
    bytes.fill(0)
    ephemeral.secretKey.fill(0)
  }
}
