import type { Metadata } from "next";
import type { ReactNode } from "react";
import "./globals.css";

export const metadata: Metadata = {
  title: "URLBase — fast, safe, honest short links",
  description:
    "Shorten links that resolve near-instantly, can be inspected before visiting, and count clicks without surveilling anyone.",
};

export default function RootLayout({ children }: { children: ReactNode }) {
  return (
    <html lang="en">
      <body>{children}</body>
    </html>
  );
}
