import type { Metadata } from "next";
import { Workspace } from "./workspace";

export const metadata: Metadata = {
  title: "Workspace dashboard | Kenri",
  robots: { index: false, follow: false },
};

export default function WorkspacePage() {
  return (
    <main id="main" className="shell content workspace">
      <Workspace />
    </main>
  );
}
