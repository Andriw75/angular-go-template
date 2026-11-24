import { describe, expect, it } from 'vitest';
import { hasLeadingZeroBits, sha256, toHex } from './captcha.sha256';

describe('sha256', () => {
  it('hashea el vector vacio', () => {
    expect(toHex(sha256(''))).toBe(
      'e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855',
    );
  });

  it('hashea abc', () => {
    expect(toHex(sha256('abc'))).toBe(
      'ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad',
    );
  });

  it('hashea un mensaje largo', () => {
    expect(toHex(sha256('abcdbcdecdefdefgefghfghighijhijkijkljklmklmnlmnomnopnopq'))).toBe(
      '248d6a61d20638b8e5c026930c3e6039a33ce45964ff2167f6ecedd419db06c1',
    );
  });

  it('detecta bits iniciales en cero', () => {
    expect(hasLeadingZeroBits(new Uint8Array([0x00, 0xff]), 8)).toBe(true);
    expect(hasLeadingZeroBits(new Uint8Array([0x00, 0x7f]), 9)).toBe(true);
    expect(hasLeadingZeroBits(new Uint8Array([0x01, 0x00]), 8)).toBe(false);
  });
});
