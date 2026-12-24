import type { Counts, Overview, Resources, WithheldItem } from "@/lib/admin";
import { logoutAdmin } from "./actions";
import styles from "./admin.module.css";

const reasons: Record<string, string> = {
  primary_source: "Fonte primária",
  source_attributed: "Atribuída à fonte",
  partial_summary: "Resumo parcial",
  plain: "Confirmada",
  offline_policy_satisfied: "Aprovada na checagem",
  retrieval_failure: "Falha na busca de evidência",
  insufficient_evidence: "Evidência insuficiente",
  contradictory_evidence: "Contradita",
  out_of_scope: "Fora de tecnologia",
  provider_failure: "Falha do provedor",
  invalid_extraction_output: "Resposta inválida da IA",
  invalid_assessment_output: "Avaliação inválida da IA",
  display_changed: "Resumo mudou",
  budget_exhausted: "Orçamento esgotado",
};
const languages: Record<string, string> = { "pt-BR": "Português", en: "Inglês", es: "Espanhol" };
const operations: Record<string, string> = { verification: "Checagem", translation: "Tradução", article_body: "Texto completo", search: "Busca", fetch: "Leitura de página" };

const dateTime = new Intl.DateTimeFormat("pt-BR", { dateStyle: "short", timeStyle: "short", timeZone: "America/Sao_Paulo" });
const number = new Intl.NumberFormat("pt-BR");
const dollars = new Intl.NumberFormat("pt-BR", { style: "currency", currency: "USD", minimumFractionDigits: 2, maximumFractionDigits: 4 });

function when(value: string | null | undefined) {
  return value ? <time dateTime={value}>{dateTime.format(new Date(value))}</time> : "—";
}

function usd(nanos: number | string) {
  return dollars.format(Number(nanos) / 1e9);
}

function Breakdown({ title, counts, labels = reasons, empty = "Nada no período." }: { title: string; counts: Counts; labels?: Record<string, string>; empty?: string }) {
  const entries = Object.entries(counts).sort((a, b) => b[1] - a[1]);
  return <div className={styles.card}>
    <h3>{title}</h3>
    {entries.length === 0 ? <p className={styles.note}>{empty}</p> : <dl className={styles.list}>
      {entries.map(([key, value]) => <div key={key}><dt>{labels[key] ?? key}</dt><dd>{number.format(value)}</dd></div>)}
    </dl>}
  </div>;
}

// Source titles are untrusted text: React renders them as text, and only
// https links are offered.
function safeURL(value: string) {
  try {
    return new URL(value).protocol === "https:" ? value : null;
  } catch {
    return null;
  }
}

function Withheld({ items }: { items: WithheldItem[] }) {
  if (items.length === 0) return <p className={styles.note}>Nenhum item coletado nos últimos 7 dias está retido.</p>;
  const groups = new Map<string, WithheldItem[]>();
  for (const item of items) groups.set(item.reason, [...(groups.get(item.reason) ?? []), item]);
  return <>{[...groups.entries()].sort((a, b) => b[1].length - a[1].length).map(([reason, list]) => <details key={reason} className={styles.group}>
    <summary>{reasons[reason] ?? reason} <span>{number.format(list.length)}</span></summary>
    <div className={styles.tableWrap}>
      <table>
        <thead><tr><th scope="col">Título</th><th scope="col">Fonte</th><th scope="col">Coleta</th><th scope="col">Checagem</th></tr></thead>
        <tbody>{list.map((item) => {
          const url = safeURL(item.url);
          return <tr key={item.id}>
            <td>{url ? <a href={url} target="_blank" rel="noopener noreferrer">{item.title}</a> : item.title}</td>
            <td>{item.source}</td><td>{when(item.collected_at)}</td><td>{when(item.checked_at)}</td>
          </tr>;
        })}</tbody>
      </table>
    </div>
  </details>)}</>;
}

function Stat({ label, value, detail }: { label: string; value: string; detail?: React.ReactNode }) {
  return <div className={styles.stat}><span>{label}</span><strong>{value}</strong>{detail ? <small>{detail}</small> : null}</div>;
}

const decimal = new Intl.NumberFormat("pt-BR", { maximumFractionDigits: 1 });
const loads = new Intl.NumberFormat("pt-BR", { minimumFractionDigits: 2, maximumFractionDigits: 2 });

function gib(bytes: number) {
  return `${decimal.format(bytes / 2 ** 30)} GiB`;
}

function uptime(seconds: number) {
  const days = Math.floor(seconds / 86400);
  return days > 0 ? `${number.format(days)} d` : `${number.format(Math.floor(seconds / 3600))} h`;
}

function share(used: number, total: number) {
  return total > 0 ? `${decimal.format((used / total) * 100)}%` : "—";
}

function Server({ resources }: { resources: Resources | null }) {
  const host = resources?.host;
  const containers = resources?.containers ?? [];
  return <>
    {host ? <div className={styles.stats}>
      <Stat label="CPU agora" value={`${decimal.format(host.cpu_percent)}%`} detail={<>{number.format(host.cpus)} {host.cpus === 1 ? "núcleo" : "núcleos"}</>} />
      <Stat label="Memória" value={share(host.memory_used_bytes, host.memory_total_bytes)} detail={<>{gib(host.memory_used_bytes)} de {gib(host.memory_total_bytes)}</>} />
      <Stat label="Disco" value={share(host.disk_used_bytes, host.disk_total_bytes)} detail={<>{gib(host.disk_used_bytes)} de {gib(host.disk_total_bytes)}</>} />
      <Stat label="Carga (1, 5, 15 min)" value={host.load.map((l) => loads.format(l)).join(" · ")} detail={<>ativo há {uptime(host.uptime_seconds)}</>} />
    </div> : <p className={styles.note}>Dados do servidor indisponíveis.</p>}
    {containers.length > 0 ? <div className={styles.tableWrap}>
      <table>
        <caption>Por contêiner, medido em {when(resources?.containers_sampled_at)}</caption>
        <thead><tr><th scope="col">Contêiner</th><th scope="col">CPU</th><th scope="col">Memória</th><th scope="col">% da memória</th></tr></thead>
        <tbody>{containers.map((c) => <tr key={c.name}>
          <td>{c.name}</td><td>{c.cpu_percent}</td><td>{c.memory_usage}</td><td>{c.memory_percent}</td>
        </tr>)}</tbody>
      </table>
    </div> : <p className={styles.note}>Uso por contêiner indisponível: amostra ausente, inválida ou com mais de 3 minutos. Verifique o timer acelera-metrics.</p>}
  </>;
}

export function Dashboard({ data }: { data: Overview }) {
  const { newsletter, articles, pipeline_24h: pipeline } = data;
  const day = pipeline.allowances_as_of_utc.utc_day;
  const month = pipeline.allowances_as_of_utc.utc_month;
  const listed = newsletter.subscribers.length;
  return <>
    <header className={styles.top}>
      <h1>Admin</h1>
      <form action={logoutAdmin}><button type="submit" className={styles.secondary}>Sair</button></form>
    </header>

    <section aria-labelledby="admin-newsletter">
      <h2 id="admin-newsletter">Newsletter</h2>
      <div className={styles.stats}>
        <Stat label="Inscritos ativos" value={number.format(newsletter.active)} />
        <Stat label="Aguardando confirmação" value={number.format(newsletter.pending)} />
        <Stat label="Cancelados" value={number.format(newsletter.canceled)} />
        <Stat label="Edições entregues (30 dias)" value={number.format(newsletter.deliveries_accepted_30d)}
          detail={<>{number.format(newsletter.deliveries_rejected_30d)} recusadas · última edição {when(newsletter.last_edition_at)}</>} />
      </div>
      {listed === 0 ? <p className={styles.note}>Nenhum inscrito ativo ou pendente.</p> : <div className={styles.tableWrap}>
        <table>
          <caption>{listed < newsletter.active + newsletter.pending ? `Os ${number.format(listed)} mais recentes` : "Inscritos ativos e pendentes"}</caption>
          <thead><tr><th scope="col">E-mail</th><th scope="col">Situação</th><th scope="col">Inscrição</th><th scope="col">Confirmação</th></tr></thead>
          <tbody>{newsletter.subscribers.map((s) => <tr key={`${s.email}-${s.created_at}`}>
            <td>{s.email}</td><td>{s.state === "active" ? "Ativo" : "Pendente"}</td><td>{when(s.created_at)}</td><td>{when(s.confirmed_at)}</td>
          </tr>)}</tbody>
        </table>
      </div>}
    </section>

    <section aria-labelledby="admin-news">
      <h2 id="admin-news">Notícias</h2>
      <div className={styles.stats}>
        <Stat label="Publicadas" value={number.format(articles.published)} detail={<>de {number.format(articles.collected)} coletadas</>} />
        <Stat label="Notícias aguardando checagem (7 dias)" value={number.format(articles.unchecked_news_7d)}
          detail={<>mais antiga: {when(articles.oldest_unchecked_news_7d)}</>} />
        <Stat label="Traduções prontas" value={number.format(Object.values(data.stored_translations).reduce((a, b) => a + b, 0))} />
        <Stat label="Textos completos" value={number.format(Object.values(data.article_bodies).reduce((a, b) => a + b, 0))} />
      </div>
      <div className={styles.grid}>
        <Breakdown title="Publicadas nas últimas 24 h" counts={articles.published_24h_by_reason} />
        <Breakdown title="Retidas nas últimas 24 h" counts={articles.withheld_24h_by_reason} />
        <Breakdown title="Traduções por idioma" counts={data.stored_translations} labels={languages} empty="Nenhuma ainda." />
        <Breakdown title="Textos completos por idioma" counts={data.article_bodies} labels={languages} empty="Nenhum ainda." />
      </div>
    </section>

    <section aria-labelledby="admin-withheld">
      <h2 id="admin-withheld">Retidas (7 dias)</h2>
      <p className={styles.note}>Itens coletados nos últimos 7 dias e atualmente retidos ou retirados, por motivo; os coletados mais recentemente primeiro. Os links abrem a fonte original.</p>
      {data.withheld_7d_partial ? <p className={styles.note} role="status">Lista parcial: mostrando os {number.format(data.withheld_7d.length)} mais recentes.</p> : null}
      <Withheld items={data.withheld_7d} />
    </section>

    <section aria-labelledby="admin-cost">
      <h2 id="admin-cost">DeepSeek</h2>
      <div className={styles.stats}>
        <Stat label="Chamadas hoje (UTC)" value={number.format(day.used_attempts)} detail={<>{number.format(day.remaining_attempts)} restantes</>} />
        <Stat label="Gasto estimado hoje" value={usd(day.estimated_used_usd_nanos)} detail={<>{usd(day.remaining_usd_nanos)} restantes</>} />
        <Stat label="Gasto estimado no mês" value={usd(month.estimated_used_usd_nanos)} detail={<>{usd(month.remaining_usd_nanos)} restantes</>} />
        <Stat label="Chamadas" value={pipeline.allowances_as_of_utc.halted ? "Pausadas" : "Liberadas"} />
      </div>
      {pipeline.provider_attempts.length > 0 ? <div className={styles.tableWrap}>
        <table>
          <caption>Últimas 24 horas. Valores estimados, não a fatura do provedor.</caption>
          <thead><tr><th scope="col">Etapa</th><th scope="col">Chamadas</th><th scope="col">Sucesso</th><th scope="col">Falha</th><th scope="col">Incertas</th><th scope="col">Custo</th></tr></thead>
          <tbody>{pipeline.provider_attempts.map((p) => <tr key={p.operation}>
            <td>{operations[p.operation] ?? p.operation}</td><td>{number.format(p.attempts)}</td><td>{number.format(p.succeeded)}</td>
            <td>{number.format(p.failed)}</td><td>{number.format(p.possibly_sent)}</td><td>{usd(p.estimated_charge_usd_nanos)}</td>
          </tr>)}</tbody>
        </table>
      </div> : null}
    </section>

    <section aria-labelledby="admin-sources">
      <h2 id="admin-sources">Fontes</h2>
      <div className={styles.tableWrap}>
        <table>
          <caption>Coletadas e publicadas nos últimos 7 dias</caption>
          <thead><tr><th scope="col">Fonte</th><th scope="col">Coletadas</th><th scope="col">Publicadas</th><th scope="col">Última coleta</th></tr></thead>
          <tbody>{[...data.sources].sort((a, b) => b.collected_7d - a.collected_7d).map((s) => <tr key={s.id}>
            <td>{s.name || s.id}</td><td>{number.format(s.collected_7d)}</td><td>{number.format(s.published_7d)}</td><td>{when(s.last_collected_at)}</td>
          </tr>)}</tbody>
        </table>
      </div>
    </section>

    <section aria-labelledby="admin-server">
      <h2 id="admin-server">Servidor</h2>
      <p className={styles.note}>CPU, memória e carga do VPS inteiro, lidas a cada abertura do painel.</p>
      <Server resources={data.resources} />
    </section>
  </>;
}
