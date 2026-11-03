"use client";

import { useEffect, useState } from "react";
import { AlertTriangle, CheckCircle2, Clock3, Layers3 } from "lucide-react";
import { Notice, Spinner } from "@/components/ui";
import { api } from "@/lib/api";
import { DashboardData } from "@/lib/types";
import { categoryLabels } from "@/lib/format";

export function DashboardView() {
  const [data, setData] = useState<DashboardData>(); const [error, setError] = useState("");
  useEffect(() => { api<DashboardData>("/admin/dashboard").then(setData).catch((cause) => setError(cause instanceof Error ? cause.message : "Erro ao carregar indicadores.")); }, []);
  if (error) return <div className="page-view"><Notice>{error}</Notice></div>;
  if (!data) return <div className="page-view"><Spinner label="Carregando indicadores" /></div>;
  const maxCategory = Math.max(1, ...data.open_by_category.map((row) => row.total));
  return <div className="page-view dashboard"><header className="page-heading"><p>Visão da operação</p><h1>Indicadores</h1></header><div className="metric-grid"><article><CheckCircle2 /><span>Resolvidos</span><strong>{data.resolved_total}</strong></article><article><AlertTriangle /><span>Fora do prazo</span><strong>{data.overdue_open}</strong></article><article><Clock3 /><span>Tempo médio</span><strong>{data.average_resolution_minutes == null ? "-" : `${Math.round(data.average_resolution_minutes)} min`}</strong></article><article><Layers3 /><span>Categorias ativas</span><strong>{data.open_by_category.length}</strong></article></div><div className="dashboard-grid"><section><h2>Chamados abertos por categoria</h2><div className="bar-list">{data.open_by_category.length ? data.open_by_category.map((row) => <div key={row.category}><header><span>{categoryLabels[row.category] ?? row.category}</span><strong>{row.total}</strong></header><span className="bar"><i style={{ width: `${Math.max(5, row.total / maxCategory * 100)}%` }} /></span></div>) : <p className="muted">Nenhum chamado aberto.</p>}</div></section><section><h2>Resoluções por pessoa</h2><div className="ranking">{data.resolved_by_user.length ? data.resolved_by_user.map((row, index) => <div key={row.user_id}><span>{index + 1}</span><div><strong>{row.name}</strong><small>{row.email}</small></div><b>{row.total}</b></div>) : <p className="muted">Nenhuma resolução registrada.</p>}</div></section></div></div>;
}
