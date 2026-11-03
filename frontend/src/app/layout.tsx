import type { Metadata } from "next";
import "./globals.css";

export const metadata: Metadata = {
  title: "Pagliaro Help Me",
  description: "Atendimento Pagliaro",
};

export default function RootLayout({ children }: Readonly<{ children: React.ReactNode }>) {
  return (
    <html lang="pt-BR">
      <body>{children}</body>
    </html>
  );
}
