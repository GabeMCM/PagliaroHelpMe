import { Suspense } from "react";
import Link from "next/link";
import { ArrowLeft } from "lucide-react";
import { Brand } from "@/components/brand";
import { PublicChat } from "@/components/public/public-chat";
import { Spinner } from "@/components/ui";

export default function TrackPage() {
  return <main className="track-page"><header className="public-header"><Brand /><Link className="text-link" href="/"><ArrowLeft /> Abrir chamado</Link></header><Suspense fallback={<Spinner />}><PublicChat /></Suspense></main>;
}
