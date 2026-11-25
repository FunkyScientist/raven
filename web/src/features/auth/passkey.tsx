import { useState } from "react";
import { startAuthentication, startRegistration, browserSupportsWebAuthn } from "@simplewebauthn/browser";
import { KeyRound } from "lucide-react";
import { Button } from "@/components/ui/button";
import { api, errorMessage, unwrap } from "@/lib/api/client";

type Opts = { publicKey: never };

function friendly(e: unknown) {
  const name = (e as { name?: string })?.name;
  if (name === "NotAllowedError" || name === "AbortError") return "Passkey prompt was closed.";
  if (name === "InvalidStateError") return "This device already has a passkey for Raven.";
  return errorMessage(e);
}

/** Runs the passkey sign-in ceremony. Also completes the password+passkey second step. */
export async function signInWithPasskey() {
  const { challengeId, options } = await unwrap(api.POST("/auth/passkey/login/begin"));
  const credential = await startAuthentication({ optionsJSON: (options as Opts).publicKey });
  return unwrap(api.POST("/auth/passkey/login/finish", { body: { challengeId, credential: credential as never } }));
}

export async function registerPasskey(name: string) {
  const { challengeId, options } = await unwrap(api.POST("/auth/passkeys/register/begin"));
  const credential = await startRegistration({ optionsJSON: (options as Opts).publicKey });
  return unwrap(api.POST("/auth/passkeys/register/finish", { body: { challengeId, credential: credential as never, name } }));
}

export const passkeysSupported = () => typeof window !== "undefined" && browserSupportsWebAuthn();

export function PasskeyLoginButton({ onDone, onError }: { onDone: () => void; onError: (m: string) => void }) {
  const [busy, setBusy] = useState(false);
  return (
    <Button
      variant="primary"
      size="lg"
      className="w-full"
      loading={busy}
      disabled={!passkeysSupported()}
      onClick={async () => {
        onError("");
        setBusy(true);
        try {
          await signInWithPasskey();
          onDone();
        } catch (e) {
          onError(friendly(e));
        } finally {
          setBusy(false);
        }
      }}
    >
      {!busy && <KeyRound />} Sign in with passkey
    </Button>
  );
}

export function PasskeyConfirm({ onDone }: { onDone: () => void }) {
  const [error, setError] = useState("");
  return (
    <div className="space-y-4">
      <PasskeyLoginButton onDone={onDone} onError={setError} />
      {error && <p className="rounded-md border border-danger/20 bg-danger/10 px-3 py-2 text-[13px] text-danger">{error}</p>}
    </div>
  );
}

export { friendly as passkeyError };
