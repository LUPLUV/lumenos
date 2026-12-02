import * as React from "react";
import { Events } from "@wailsio/runtime";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { AppCloseRequested, type ShowInfo } from "@/lib/api";
import { ShowService, guarded } from "@/store/console";

/**
 * Shown when the window is closed while the show has unsaved changes. The
 * backend cancels the close and emits app:close-requested; the user then
 * saves, discards, or cancels closing.
 */
export function UnsavedChangesDialog() {
  const [show, setShow] = React.useState<ShowInfo | null>(null);
  const [busy, setBusy] = React.useState(false);

  React.useEffect(() => Events.On(AppCloseRequested, (ev) => setShow(ev.data)), []);

  const close = () => void guarded(() => ShowService.ConfirmClose());

  const save = async () => {
    setBusy(true);
    try {
      // SaveShow prompts for a path on new shows; null means that dialog was cancelled.
      const saved = await guarded(() => ShowService.SaveShow());
      if (saved) close();
    } finally {
      setBusy(false);
    }
  };

  return (
    <Dialog open={show !== null} onOpenChange={(o) => !o && !busy && setShow(null)}>
      <DialogContent className="max-w-md">
        <DialogHeader>
          <DialogTitle>Save changes before closing?</DialogTitle>
          <DialogDescription>
            “{show?.name || "Untitled"}” has unsaved changes. They will be lost if you don't save them.
          </DialogDescription>
        </DialogHeader>
        <DialogFooter className="justify-between">
          <Button variant="destructive" disabled={busy} onClick={close}>
            Discard
          </Button>
          <div className="flex gap-2">
            <Button variant="outline" disabled={busy} onClick={() => setShow(null)}>
              Cancel
            </Button>
            <Button disabled={busy} onClick={() => void save()} autoFocus>
              Save
            </Button>
          </div>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
