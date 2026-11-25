import { KeyRound } from "lucide-react";
import { Button } from "@/components/ui/button";

// Passkey flows land in a later step; these keep the login page wired up.
export function PasskeyLoginButton(_: { onDone: () => void; onError: (m: string) => void }) {
  return (
    <Button variant="primary" size="lg" className="w-full" disabled>
      <KeyRound /> Sign in with passkey
    </Button>
  );
}

export function PasskeyConfirm(_: { onDone: () => void }) {
  return (
    <Button variant="primary" size="lg" className="w-full" disabled>
      <KeyRound /> Use passkey
    </Button>
  );
}
