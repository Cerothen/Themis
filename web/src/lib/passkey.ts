import { browserSupportsWebAuthn, startAuthentication, startRegistration, WebAuthnError, type PublicKeyCredentialCreationOptionsJSON, type PublicKeyCredentialRequestOptionsJSON } from '@simplewebauthn/browser';
import { api, unwrap } from '../api/client';
import i18n from '../i18n';

/** Whether this browser, at this address, can use passkeys of an account here. */
export const passkeysWork = (host?: string) => !!host && host === location.hostname && browserSupportsWebAuthn();

/** Browsers say "not allowed" for everything, a closed window included. */
function said(e: unknown): unknown {
  if (e instanceof WebAuthnError && e.code === 'ERROR_AUTHENTICATOR_PREVIOUSLY_REGISTERED') return new Error(i18n.t('step.passkeyKnown'));
  if (e instanceof WebAuthnError || (e instanceof Error && ['NotAllowedError', 'AbortError', 'SecurityError', 'InvalidStateError'].includes(e.name))) return new Error(i18n.t('step.passkeyStopped'));
  return e;
}

export async function signInWithPasskey() {
  const { options } = await unwrap(api.POST('/api/v1/auth/passkey/start'));
  const answer = await startAuthentication({ optionsJSON: options as PublicKeyCredentialRequestOptionsJSON }).catch((e: unknown) => { throw said(e); });
  await unwrap(api.POST('/api/v1/auth/passkey', { body: { answer } }));
}

/** Makes a passkey and returns the recovery codes when it is the first second step. */
export async function addPasskey(name: string) {
  const { options } = await unwrap(api.POST('/api/v1/me/passkeys/start'));
  const answer = await startRegistration({ optionsJSON: options as PublicKeyCredentialCreationOptionsJSON }).catch((e: unknown) => { throw said(e); });
  return (await unwrap(api.POST('/api/v1/me/passkeys', { body: { name, answer } }))).recoveryCodes ?? [];
}
