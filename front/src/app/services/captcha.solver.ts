import { sha256PaddedInto } from './captcha.sha256';

const encoder = new TextEncoder();
const nonceLength = 8;

/**
 * Busca un nonce hexadecimal de 8 caracteres tal que
 * SHA256(challenge + ":" + nonce) tenga `difficulty` bits iniciales en cero.
 * No usa librerías externas ni bloquea el hilo principal cuando se ejecuta
 * dentro del worker.
 */
export function solveCaptchaPoW(
  challenge: string,
  difficulty: number,
  maxIterations = 20_000_000,
  timeoutMs = 20_000,
): string | null {
  if (difficulty < 1 || difficulty > 32) {
    throw new Error('dificultad de captcha invalida');
  }

  const prefix = encoder.encode(challenge + ':');
  const messageLength = prefix.length + nonceLength;
  const paddedLength = ((messageLength + 9 + 63) >> 6) << 6;
  const padded = new Uint8Array(paddedLength);
  padded.set(prefix);
  padded[messageLength] = 0x80;

  const view = new DataView(padded.buffer);
  view.setUint32(paddedLength - 8, 0);
  view.setUint32(paddedLength - 4, messageLength * 8);

  const H = new Uint32Array(8);
  const w = new Uint32Array(64);
  const shift = 32 - difficulty;
  const deadline = Date.now() + timeoutMs;

  for (let i = 0; i < maxIterations; i++) {
    const nonce = i.toString(16).padStart(nonceLength, '0');
    for (let j = 0; j < nonceLength; j++) {
      padded[prefix.length + j] = nonce.charCodeAt(j);
    }

    sha256PaddedInto(padded, H, w);
    if (H[0] >>> shift === 0) {
      return nonce;
    }

    if ((i & 0x3fff) === 0 && Date.now() > deadline) {
      return null;
    }
  }
  return null;
}
