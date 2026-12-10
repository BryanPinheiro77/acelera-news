import Link from "next/link";

export function SiteFooter({ surface = "project" }: { surface?: "project" | "feed" }) {
  return (
    <footer className="site-footer">
      <div>
        <Link className="footer-name" href={surface === "feed" ? "/feed" : "/"}>acelera news</Link>
        <p>Projeto independente para a comunidade AceleraDev.<br />Sem vínculo oficial com a mentoria.</p>
      </div>
      {surface === "feed" ? <p><Link href="/">Sobre o projeto</Link></p> : <p>Tecnologia se acompanha.<br /><span>Conhecimento se compartilha.</span></p>}
    </footer>
  );
}
