import Link from "next/link";
import { getI18n } from "@/lib/i18n/server";

export async function SiteFooter({ surface = "project" }: { surface?: "project" | "feed" }) {
  const { messages: m } = await getI18n();
  return (
    <footer className="site-footer">
      <div>
        <Link className="footer-name" href={surface === "feed" ? "/feed" : "/"}>acelera news</Link>
      </div>
      {surface === "feed" ? <p><Link href="/">{m.about}</Link></p> : <p>{m.footerFirst}<br /><span>{m.footerSecond}</span></p>}
    </footer>
  );
}
