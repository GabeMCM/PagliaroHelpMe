import Link from "next/link";
import { ArrowRight, Clock3, LockKeyhole } from "lucide-react";
import { Brand } from "@/components/brand";
import { CreateCallForm } from "@/components/public/create-call-form";

export default function Home() {
  return <main className="public-page">
    <header className="public-header"><Brand /><Link className="text-link" href="/acompanhar">Acompanhar <ArrowRight /></Link></header>
    <div className="public-layout">
      <aside className="public-context"><p className="eyebrow">Atendimento Pagliaro</p><h2>Ajuda clara, do início ao fim.</h2><p>Abra sua solicitação em poucos passos e acompanhe cada resposta pelo número do chamado.</p><ul><li><Clock3 /> Atendimento organizado</li><li><LockKeyhole /> Seus dados protegidos</li></ul></aside>
      <CreateCallForm />
    </div>
    <footer className="public-footer"><span>© {new Date().getFullYear()} Pagliaro</span><Link href="/admin">Área interna</Link></footer>
  </main>;
}
