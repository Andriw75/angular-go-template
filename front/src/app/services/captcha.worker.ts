import { solveCaptchaPoW } from './captcha.solver';

interface CaptchaWorkerRequest {
  challenge: string;
  difficulty: number;
}

const context = self as unknown as Worker;

context.onmessage = (event: MessageEvent<CaptchaWorkerRequest>) => {
  try {
    const nonce = solveCaptchaPoW(event.data.challenge, event.data.difficulty);
    if (nonce) {
      context.postMessage({ type: 'found', nonce });
      return;
    }
    context.postMessage({ type: 'error', error: 'timeout' });
  } catch (error) {
    context.postMessage({
      type: 'error',
      error: error instanceof Error ? error.message : 'captcha_error',
    });
  }
};
