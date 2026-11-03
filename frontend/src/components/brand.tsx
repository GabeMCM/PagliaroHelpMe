import Image from "next/image";
import Link from "next/link";

export function Brand({ compact = false }: { compact?: boolean }) {
  return (
    <Link className={`brand ${compact ? "brand--compact" : ""}`} href="/" aria-label="Pagliaro - início">
      <Image src="/brand/pagliaro.svg" width={420} height={92} priority alt="Pagliaro" />
      {!compact && <span>Help Me</span>}
    </Link>
  );
}
