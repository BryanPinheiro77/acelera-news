import Link from "next/link";
import { GitHubLogoIcon } from "@radix-ui/react-icons";
import { getI18n } from "@/lib/i18n/server";
import { legalContact } from "@/lib/legal";
import { Logo } from "./logo";

const repository = "https://github.com/BryanPinheiro77/acelera-news";

// Grouped the way people scan a footer: what to read, the project, the rules.
export async function SiteFooter({ surface = "project" }: { surface?: "project" | "feed" }) {
  const { messages: m } = await getI18n();
  const external = { target: "_blank", rel: "noreferrer" } as const;
  const groups = [
    { title: m.footerRead, links: [
      { label: m.news, href: "/feed" },
      { label: m.papers, href: "/papers" },
      { label: m.newsletter, href: "/newsletter" },
      ...(surface === "feed" ? [{ label: m.about, href: "/" }] : []),
    ] },
    { title: m.footerProject, links: [
      { label: "GitHub", href: repository, external: true },
      { label: m.footerIssues, href: `${repository}/issues`, external: true },
      { label: m.footerLicenseShort, href: `${repository}/blob/main/LICENSE`, external: true },
    ] },
    { title: m.footerLegal, links: [
      { label: m.privacyPolicy, href: "/privacy" },
      { label: m.termsOfUse, href: "/terms" },
      { label: m.footerContact, href: `mailto:${legalContact}` },
    ] },
  ];
  return (
    <footer className="site-footer">
      <div className="footer-main">
        <div className="footer-brand">
          <Link className="footer-logo" href={surface === "feed" ? "/feed" : "/"} aria-label={m.home}><Logo /></Link>
          <p className="footer-tagline">{m.footerFirst} <span>{m.footerSecond}</span></p>
          <p className="footer-community">{m.footerCommunity}</p>
        </div>
        <nav className="footer-groups" aria-label={m.footerNav}>
          {groups.map((group) => <div key={group.title}>
            <h2>{group.title}</h2>
            <ul>{group.links.map((link) => <li key={link.href}>
              {"external" in link ? <a href={link.href} {...external}>{link.label}</a> : link.href.startsWith("mailto:") ? <a href={link.href}>{link.label}</a> : <Link href={link.href}>{link.label}</Link>}
            </li>)}</ul>
          </div>)}
        </nav>
      </div>
      <div className="footer-bottom">
        <p className="footer-legal"><span>© 2026 Acelera News</span><span>{m.footerPrivacyNote}</span></p>
        <p className="footer-credit">
          <span>{m.footerMadeBy}</span>
          <a className="footer-author" href="https://github.com/BryanPinheiro77" {...external}><GitHubLogoIcon aria-hidden="true" />BryanPinheiro77</a>
        </p>
      </div>
    </footer>
  );
}
