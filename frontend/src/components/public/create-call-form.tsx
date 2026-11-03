"use client";

import { FormEvent, useState } from "react";
import { ArrowRight, CheckCircle2, Headphones } from "lucide-react";
import Link from "next/link";
import { api } from "@/lib/api";
import { Notice, Spinner } from "@/components/ui";

export function CreateCallForm() {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [callId, setCallId] = useState("");

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setBusy(true); setError("");
    const form = new FormData(event.currentTarget);
    const contact = String(form.get("contact") ?? "").replace(/\D/g, "");
    try {
      const result = await api<{ id: string }>("/calls", {
        method: "POST",
        body: JSON.stringify({
          name: form.get("name"), contact,
          category: form.get("category"), description: form.get("description"),
        }),
      });
      setCallId(result.id);
    } catch (cause) { setError(cause instanceof Error ? cause.message : "Não foi possível abrir o chamado."); }
    finally { setBusy(false); }
  }

  if (callId) return (
    <div className="success-state">
      <CheckCircle2 aria-hidden="true" />
      <h2>Chamado aberto</h2>
      <p>Guarde este número para acompanhar o atendimento:</p>
      <strong>{callId}</strong>
      <Link className="button button--primary" href={`/acompanhar?id=${encodeURIComponent(callId)}`}>Acompanhar chamado <ArrowRight /></Link>
    </div>
  );

  return (
    <form className="public-form" onSubmit={submit}>
      <div className="form-heading"><span className="form-icon"><Headphones /></span><div><h1>Como podemos ajudar?</h1><p>Conte o que aconteceu. Nossa equipe acompanha por aqui.</p></div></div>
      {error && <Notice>{error}</Notice>}
      <label>Seu nome<input required name="name" autoComplete="name" maxLength={200} /></label>
      <label>Celular com DDD<input required name="contact" inputMode="numeric" autoComplete="tel" placeholder="11999999999" pattern="\D*\d(?:\D*\d){10}\D*" /></label>
      <label>Assunto<select required name="category" defaultValue=""><option value="" disabled>Selecione uma opção</option><option value="acesso">Acesso</option><option value="financeiro">Financeiro</option><option value="tecnico">Problema técnico</option><option value="suporte_geral">Outro assunto</option></select></label>
      <label>O que aconteceu?<textarea required name="description" maxLength={1000} rows={5} placeholder="Descreva com detalhes para agilizar o atendimento" /></label>
      <button className="button button--primary button--wide" disabled={busy}>{busy ? <Spinner label="Abrindo chamado" /> : <>Abrir chamado <ArrowRight /></>}</button>
    </form>
  );
}
