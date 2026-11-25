import { KeyRound } from "lucide-react";
import { Section, EmptyState } from "@/components/page";

export function PasskeysSection() {
  return (
    <Section title="Passkeys" description="Sign in with Touch ID, Windows Hello, your phone or a security key.">
      <EmptyState icon={KeyRound} title="Passkeys are coming soon" description="You'll be able to register passkeys here." />
    </Section>
  );
}
