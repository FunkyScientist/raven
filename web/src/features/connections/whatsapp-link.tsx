import { Dialog, DialogContent } from "@/components/ui/dialog";
import type { Connection } from "./queries";

// Placeholder until the WhatsApp manager lands.
export function WhatsAppLinkDialog({ open, onOpenChange }: { connection: Connection; open: boolean; onOpenChange: (o: boolean) => void }) {
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent title="Link WhatsApp" description="Linking is coming in the next step." />
    </Dialog>
  );
}

export async function unlinkWhatsApp(id: string) {
  const res = await fetch(`/admin/api/connections/${id}/whatsapp/unlink`, { method: "POST", headers: { "Content-Type": "application/json" } });
  if (!res.ok) throw new Error("Unlink failed");
}
