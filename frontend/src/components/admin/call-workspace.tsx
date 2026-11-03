"use client";

import { FormEvent, useEffect, useRef, useState } from "react";
import { ArrowLeft, ChevronDown, ChevronUp, CircleCheck, Hand, History, Info, LifeBuoy, LockKeyhole, Send, Trash2 } from "lucide-react";
import { Modal, Notice, Spinner } from "@/components/ui";
import { api } from "@/lib/api";
import { AuditEvent, CallDetail, User } from "@/lib/types";
import { categoryLabels, dateTime, phone, statusLabels } from "@/lib/format";

export function CallWorkspace({ detail, user, onBack, onRefresh }: { detail: CallDetail; user: User; onBack: () => void; onRefresh: () => Promise<void> }) {
  const { call } = detail;
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [infoOpen, setInfoOpen] = useState(false);
  const [actionsOpen, setActionsOpen] = useState(false);
  const [dialog, setDialog] = useState<"help" | "note" | "delete">();
  const bottom = useRef<HTMLDivElement>(null);

  useEffect(() => { bottom.current?.scrollIntoView({ block: "end" }); }, [detail.messages.length, call.id]);
  async function action(path: string, init: RequestInit = {}) { setBusy(true); setError(""); try { await api(`/admin/calls/${encodeURIComponent(call.id)}${path}`, init); await onRefresh(); return true; } catch (cause) { setError(cause instanceof Error ? cause.message : "Não foi possível concluir a operação."); return false; } finally { setBusy(false); } }
  async function assign() { await action("/assign", { method: "POST" }); }
  async function status(next: string) { await action("", { method: "PATCH", body: JSON.stringify({ status: next }) }); }
  async function send(event: FormEvent<HTMLFormElement>) { event.preventDefault(); const form = event.currentTarget; const data = new FormData(form); const text = String(data.get("text") ?? "").trim(); if (!text) return; if (await action("/messages", { method: "POST", body: JSON.stringify({ text }) })) form.reset(); }
  async function dialogSubmit(event: FormEvent<HTMLFormElement>) { event.preventDefault(); const data = new FormData(event.currentTarget); let ok = false; if (dialog === "help") ok = await action("/request-help", { method: "POST", body: JSON.stringify({ reason: data.get("reason") }) }); if (dialog === "note") ok = await action("/internal-note", { method: "PATCH", body: JSON.stringify({ internal_note: data.get("internal_note") }) }); if (dialog === "delete") ok = await action("", { method: "DELETE", body: JSON.stringify({ current_password: data.get("current_password") }) }); if (ok) { setDialog(undefined); if (dialog === "delete") onBack(); } }
  function control(value: string) { if (value === "help" || value === "note" || value === "delete") { setInfoOpen(false); setDialog(value); return; } if (value === "reopen") { void action("/reopen", { method: "POST" }); return; } void status(value); }

  const canWrite = call.status !== "encerrado" && (call.assigned_user_id === user.id || user.role === "dev");
  return <div className="call-workspace">
    <header className="workspace-header"><button className="icon-button workspace-back" onClick={onBack} aria-label="Voltar para a fila"><ArrowLeft /></button><div><span>Solicitante</span><strong>{call.name}</strong></div>{!call.assigned_user_id && <button className="button button--primary assume-button" onClick={assign} disabled={busy}><Hand /> Assumir</button>}</header>
    <button className="ticket-strip" onClick={() => setInfoOpen(true)} title={call.id}><span>Chamado</span><strong>{call.id}</strong><Info /></button>
    {error && <div className="workspace-alert"><Notice>{error}</Notice></div>}
    <div className="workspace-main">
      <section className="chat-panel">
        <div className="message-list">
          <article className="message message--client"><div><strong>{call.name}</strong><time>{dateTime(call.created_at)}</time></div><p>{call.description}</p></article>
          {detail.messages.map((message) => <article key={message.id} className={`message ${message.author === "admin" ? "message--team" : "message--system"}`}><div><strong>{message.author === "admin" ? "Equipe Pagliaro" : "Atualização"}</strong><time>{dateTime(message.timestamp)}</time></div><p>{message.text}</p></article>)}<div ref={bottom} />
        </div>
        <form className="chat-composer" onSubmit={send}><label className="sr-only" htmlFor="reply">Mensagem</label><textarea id="reply" name="text" placeholder={canWrite ? "Escreva uma resposta" : call.status === "encerrado" ? "Chamado encerrado" : "Assuma o chamado para responder"} rows={1} maxLength={2000} disabled={!canWrite || busy} /><button className="button button--primary" disabled={!canWrite || busy} aria-label="Enviar mensagem">{busy ? <Spinner label="" /> : <Send />}</button></form>
      </section>
      <CallInfo detail={detail} onAction={control} busy={busy} user={user} />
    </div>
    <div className={`mobile-actions ${actionsOpen ? "mobile-actions--open" : ""}`}><button className="mobile-actions__handle" onClick={() => setActionsOpen(!actionsOpen)} aria-expanded={actionsOpen}><span>Opções do chamado</span>{actionsOpen ? <ChevronDown /> : <ChevronUp />}</button>{actionsOpen && <div className="mobile-actions__body"><button onClick={() => setInfoOpen(true)}><Info /> Informações e histórico</button>{call.status !== "encerrado" ? <button onClick={() => void status("encerrado")}><CircleCheck /> Encerrar</button> : <button onClick={() => void action("/reopen", { method: "POST" })}><History /> Reabrir</button>}<button onClick={() => setDialog("help")}><LifeBuoy /> Pedir ajuda</button><button onClick={() => setDialog("note")}><LockKeyhole /> Nota interna</button>{user.role === "dev" && <button className="danger" onClick={() => setDialog("delete")}><Trash2 /> Excluir chamado</button>}</div>}</div>
    {infoOpen && <Modal title="Informações do chamado" onClose={() => setInfoOpen(false)}><CallInfo detail={detail} mobile user={user} onAction={control} busy={busy} /></Modal>}
    {dialog && <Modal title={dialog === "help" ? "Pedir ajuda" : dialog === "note" ? "Nota interna" : "Excluir chamado"} onClose={() => setDialog(undefined)}><form className="stack-form" onSubmit={dialogSubmit}>{dialog === "help" && <label>Motivo<textarea name="reason" required rows={4} /></label>}{dialog === "note" && <label>Nota visível somente para a equipe<textarea name="internal_note" defaultValue={call.internal_note} rows={6} maxLength={4000} /></label>}{dialog === "delete" && <><Notice>Esta ação é permanente.</Notice><label>Sua senha<input name="current_password" type="password" required /></label></>}<button className={`button ${dialog === "delete" ? "button--danger" : "button--primary"}`} disabled={busy}>{busy ? <Spinner /> : "Confirmar"}</button></form></Modal>}
  </div>;
}

function CallInfo({ detail, mobile = false, onAction, busy, user }: { detail: CallDetail; mobile?: boolean; onAction: (action: string) => void; busy: boolean; user: User }) {
  const [tab, setTab] = useState<"info" | "history">("info"); const call = detail.call;
  return <aside className={`call-info ${mobile ? "call-info--mobile" : ""}`}><div className="info-tabs"><button className={tab === "info" ? "active" : ""} onClick={() => setTab("info")}><Info /> Informações</button><button className={tab === "history" ? "active" : ""} onClick={() => setTab("history")}><History /> Histórico</button></div>{tab === "info" ? <div className="info-scroll"><dl><dt>Status</dt><dd><span className={`status status--${call.status}`}>{statusLabels[call.status]}</span></dd><dt>Categoria</dt><dd>{categoryLabels[call.category] ?? call.category}</dd><dt>Contato</dt><dd><a href={`tel:${call.contact}`}>{phone(call.contact)}</a></dd><dt>Responsável</dt><dd>{call.assigned_user_name ?? "Ainda não atribuído"}</dd><dt>Aberto em</dt><dd>{dateTime(call.created_at)}</dd><dt>Prazo SLA</dt><dd>{dateTime(call.sla_due_at)}</dd></dl>{call.help_request_reason && <div className="highlight-note"><strong>Ajuda solicitada</strong><p>{call.help_request_reason}</p></div>}{call.internal_note && <div className="internal-note"><strong>Nota interna</strong><p>{call.internal_note}</p></div>}<div className="info-actions">{call.status !== "encerrado" ? <button className="button button--secondary" onClick={() => onAction("encerrado")} disabled={busy}><CircleCheck /> Encerrar</button> : <button className="button button--secondary" onClick={() => onAction("reopen")} disabled={busy}><History /> Reabrir</button>}<button className="button button--quiet" onClick={() => onAction("help")}><LifeBuoy /> Pedir ajuda</button><button className="button button--quiet" onClick={() => onAction("note")}><LockKeyhole /> Nota interna</button>{user.role === "dev" && <button className="button button--danger" onClick={() => onAction("delete")}><Trash2 /> Excluir</button>}</div></div> : <HistoryList events={detail.audit_events ?? []} />}</aside>;
}

function HistoryList({ events }: { events: AuditEvent[] }) { return <div className="history-scroll">{events.length ? events.map((event) => <article key={event.id}><span /><div><strong>{historyLabel(event.action)}</strong><p>{event.actor_user_name ?? "Sistema"}</p><time>{dateTime(event.created_at)}</time></div></article>) : <div className="empty-state"><p>Nenhum evento registrado.</p></div>}</div>; }
function historyLabel(action: string) { const labels: Record<string, string> = { call_created: "Chamado aberto", call_assigned: "Chamado assumido", call_status_updated: "Status alterado", call_message_added: "Resposta enviada", call_help_requested: "Ajuda solicitada", call_internal_note_updated: "Nota interna atualizada", call_reopened: "Chamado reaberto" }; return labels[action] ?? action.replaceAll("_", " "); }
