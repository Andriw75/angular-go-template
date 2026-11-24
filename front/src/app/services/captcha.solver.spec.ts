import { describe, expect, it } from 'vitest';
import { hasLeadingZeroBits, sha256 } from './captcha.sha256';
import { solveCaptchaPoW } from './captcha.solver';

describe('solveCaptchaPoW', () => {
  it('encuentra un nonce valido', () => {
    const challenge = 'challenge-de-prueba';
    const difficulty = 8;
    const nonce = solveCaptchaPoW(challenge, difficulty, 1_000_000, 5000);

    expect(nonce).toBeTruthy();
    expect(hasLeadingZeroBits(sha256(`${challenge}:${nonce}`), difficulty)).toBe(true);
  });

  it('rechaza dificultades fuera de rango', () => {
    expect(() => solveCaptchaPoW('x', 0)).toThrow();
    expect(() => solveCaptchaPoW('x', 33)).toThrow();
  });
});
