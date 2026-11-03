"use client";

import { AlertCircle, CheckCircle2, LoaderCircle, X } from "lucide-react";
import { ReactNode } from "react";

export function Spinner({ label = "Carregando" }: { label?: string }) {
  return <span className="spinner"><LoaderCircle aria-hidden="true" />{label}</span>;
}

export function Notice({ children, tone = "error" }: { children: ReactNode; tone?: "error" | "success" | "info" }) {
  const Icon = tone === "success" ? CheckCircle2 : AlertCircle;
  return <div className={`notice notice--${tone}`} role={tone === "error" ? "alert" : "status"}><Icon aria-hidden="true" />{children}</div>;
}

export function Modal({ title, children, onClose }: { title: string; children: ReactNode; onClose: () => void }) {
  return (
    <div className="modal-backdrop" role="presentation" onMouseDown={(event) => event.target === event.currentTarget && onClose()}>
      <section className="modal" role="dialog" aria-modal="true" aria-labelledby="modal-title">
        <header><h2 id="modal-title">{title}</h2><button className="icon-button" onClick={onClose} aria-label="Fechar"><X /></button></header>
        <div className="modal__body">{children}</div>
      </section>
    </div>
  );
}
