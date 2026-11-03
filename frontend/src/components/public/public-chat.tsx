"use client";

import { FormEvent, useEffect, useRef, useState } from "react";
import { Search } from "lucide-react";
import { useSearchParams } from "next/navigation";
import { api } from "@/lib/api";
import { CallDetail } from "@/lib/types";
import { dateTime, statusLabels } from "@/lib/format";
import { Notice, Spinner } from "@/components/ui";

export function PublicChat() {
  const params = useSearchParams();
  const [id, setId] = useState(params.get("id") ?? "");
  const [detail, setDetail] = useState<CallDetail>();
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const bottom = useRef<HTMLDivElement>(null);

  async function load(ticketId: string) {
    const normalized = ticketId.trim();
    if (!normalized) return;
    setBusy(true); setError(""); setDetail(undefined);
    try { setDetail(await api<CallDetail>(`/calls/${encodeURIComponent(normalized)}`)); }
    catch (cause) { setError(cause instanceof Error ? cause.message : "Chamado não encontrado."); }
    finally { setBusy(false); }
  }

  useEffect(() => { if (params.get("id")) void load(params.get("id")!); }, [params]);
  useEffect(() => { bottom.current?.scrollIntoView({ block: "end" }); }, [detail]);

  function submit(event: FormEvent) { event.preventDefault(); void load(id); }

  return (
    <section className={`tracking ${detail ? "tracking--open" : ""}`}>
      <form className="track-search" onSubmit={submit}>
        <div><h1>Acompanhar chamado</h1><p>Digite o número recebido na abertura.</p></div>
        <label><span>Número do chamado</span><div className="input-action"><input value={id} onChange={(event) => setId(event.target.value)} required /><button className="button button--primary" disabled={busy}>{busy ? <Spinner label="Buscando" /> : <><Search /> Abrir</>}</button></div></label>
        {error && <Notice>{error}</Notice>}
      </form>
      {detail && <div className="public-chat">
        <header><div><span>Chamado</span><strong title={detail.call.id}>{detail.call.id}</strong></div><span className={`status status--${detail.call.status}`}>{statusLabels[detail.call.status]}</span></header>
        <div className="message-list" aria-live="polite">
          <article className="message message--client"><div><strong>Você</strong><time>{dateTime(detail.call.created_at)}</time></div><p>{detail.call.description}</p></article>
          {detail.messages.map((message) => <article className={`message ${message.author === "admin" ? "message--team" : "message--system"}`} key={message.id}><div><strong>{message.author === "admin" ? "Equipe Pagliaro" : "Atualização"}</strong><time>{dateTime(message.timestamp)}</time></div><p>{message.text}</p></article>)}
          <div ref={bottom} />
        </div>
        <footer>As novas respostas aparecem ao consultar novamente.</footer>
      </div>}
    </section>
  );
}
