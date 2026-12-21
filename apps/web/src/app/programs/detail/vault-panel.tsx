"use client";

import { useState, type RefObject } from "react";
import { decryptVault, encryptVault, type VaultEnvelope } from "../../../../../../packages/consent/vault.mjs";
import { clearVault, loadVaultEnvelope, saveVaultEnvelope } from "../../../lib/vault-idb";

type Props = {
  formRef: RefObject<HTMLFormElement | null>;
  checkId: string;
  inputIds: string[];
  ready: boolean;
  onRestore: (count: number) => void;
};

export function VaultPanel({ formRef, checkId, inputIds, ready, onRestore }: Props) {
  const [passphrase, setPassphrase] = useState("");
  const [message, setMessage] = useState("");
  const [busy, setBusy] = useState(false);
  const [confirming, setConfirming] = useState(false);
  // Answers are stored per checker: the same input name can mean a different limit elsewhere.
  const key = `answers:${checkId}`;

  async function attempt(action: () => Promise<string>, failure: string) {
    setBusy(true);
    setMessage("Working…");
    try {
      setMessage(await action());
    } catch {
      setMessage(failure);
    } finally {
      setBusy(false);
    }
  }

  function save() {
    void attempt(async () => {
      const form = formRef.current;
      if (!form) throw new Error("No form");
      const data = new FormData(form);
      const answers: Record<string, string> = {};
      for (const id of inputIds) {
        const value = data.get(id);
        if (typeof value === "string" && value) answers[id] = value;
      }
      if (!Object.keys(answers).length) return "Answer at least one question first.";
      await saveVaultEnvelope(key, await encryptVault(passphrase, answers));
      setPassphrase("");
      return "Answers saved, encrypted, on this device.";
    }, "Your answers could not be saved.");
  }

  function unlock() {
    void attempt(async () => {
      const envelope = await loadVaultEnvelope<VaultEnvelope>(key);
      if (!envelope) return "No saved answers for this check.";
      const answers = (await decryptVault(passphrase, envelope)) as Record<string, unknown>;
      const form = formRef.current;
      if (!form) throw new Error("No form");
      // A question ID such as "reset" or "elements" would shadow these form members.
      HTMLFormElement.prototype.reset.call(form);
      const controls = Object.getOwnPropertyDescriptor(HTMLFormElement.prototype, "elements")!.get!.call(form) as HTMLFormControlsCollection;
      let count = 0;
      for (const id of inputIds) {
        const value = answers[id];
        const field = controls.namedItem(id);
        if (typeof value !== "string") continue;
        if (field instanceof RadioNodeList || field instanceof HTMLInputElement) {
          field.value = value;
          count += 1;
        }
      }
      onRestore(count);
      setPassphrase("");
      return "Saved answers filled in.";
    }, "Could not unlock. Check your passphrase and try again.");
  }

  function clear() {
    setConfirming(false);
    void attempt(async () => {
      await clearVault();
      setPassphrase("");
      return "Local vault cleared.";
    }, "The vault could not be cleared.");
  }

  return (
    <details className="panel">
      <summary>Save my answers on this device (optional)</summary>
      <p className="muted">Answers are encrypted with your passphrase and never uploaded. A forgotten passphrase cannot be recovered.</p>
      <label className="question">
        Passphrase (at least 8 characters to save)
        <input type="password" autoComplete="off" value={passphrase} onChange={(event) => setPassphrase(event.target.value)} />
      </label>
      <div className="actions">
        <button type="button" className="secondary" disabled={busy || !ready || passphrase.length < 8} onClick={save}>Save answers</button>
        <button type="button" className="secondary" disabled={busy || !ready || !passphrase} onClick={unlock}>Unlock saved answers</button>
        <button type="button" className="secondary" disabled={busy} onClick={() => setConfirming(true)}>Clear local vault</button>
      </div>
      {confirming && (
        <div className="actions">
          <p>Delete saved answers for all checks on this device?</p>
          <button type="button" className="secondary" disabled={busy} onClick={clear}>Yes, delete</button>
          <button type="button" className="secondary" onClick={() => setConfirming(false)}>Cancel</button>
        </div>
      )}
      <p role="status">{message}</p>
    </details>
  );
}
