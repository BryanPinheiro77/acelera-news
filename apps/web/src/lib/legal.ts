import type { Locale } from "./i18n/locales";

// Draft legal pages. Every statement describes what the code does today:
// the language cookie (actions/language.ts), the theme in localStorage
// (theme-control.tsx), tab-scoped release restoration (release-watch.ts), the in-memory request limit keyed by IP
// (httpapi/client_limit.go), no analytics and no access logs in Caddy, and the
// newsletter (newsletterdelivery, ADR 0050/0053; Resend's retention from
// https://resend.com/security/gdpr, checked 2026-12-22) and the daily database
// dumps kept for 7 days (deploy/compose.yaml, ADR 0068). The account section
// (ADR 0023, 0069, 0070) appears only while the account page is enabled.
// Revise these together with any change to data handling.

export const legalUpdated = "2027-01-02";
export const legalContact = "bryan.pinheiro77@hotmail.com";

type Section = { heading: string; body: string[] };
type LegalPage = { title: string; intro: string; sections: Section[] };

export const privacy: Record<Locale, LegalPage> = {
  "pt-BR": {
    title: "Política de Privacidade",
    intro: "O Acelera News é um projeto de código aberto mantido por Bryan Pinheiro. Esta página explica quais dados o site usa e por quê.",
    sections: [
      { heading: "Sem conta e sem rastreadores", body: ["A leitura é aberta e não pede cadastro. O site não usa ferramentas de análise, publicidade, pixels nem cookies de rastreamento."] },
      { heading: "Newsletter", body: ["A newsletter semanal é opcional e não pede conta. Para assinar, você informa seu e-mail e confirma pelo link que enviamos; cada edição traz um link para cancelar. Guardamos o endereço, a data do consentimento e o estado da inscrição.", "Inscrições não confirmadas são apagadas após 7 dias. O cancelamento apaga o endereço imediatamente. Registros técnicos sem o endereço são mantidos por até 90 dias para impedir duplicatas e investigar falhas. Eles incluem uma chave pseudônima do destinatário, estado e identificador de envio, e não são dados anônimos.", "Os e-mails são enviados pelo Resend, que recebe o endereço e a mensagem. O Resend guarda o conteúdo dos e-mails e os registros de envio por 30 dias, nos Estados Unidos. Ele não apaga um e-mail enviado antes desse prazo, a não ser por pedido de exclusão que encaminhamos a ele. Uma mensagem já em processamento pode chegar após o cancelamento. Não usamos pixels de abertura nem rastreamento de cliques."] },
      { heading: "O que fica no seu navegador", body: [
        "Um cookie chamado acelera-news-language guarda o idioma da interface que você escolheu, por até um ano. Ele não identifica você e serve só para mostrar o site no idioma certo.",
        "O tema claro, escuro ou do sistema fica salvo no armazenamento local do seu navegador e não é enviado ao servidor.",
        "Para restaurar a leitura depois de uma atualização do site, a aba pode guardar o endereço da página, a posição de rolagem e a data no armazenamento de sessão do navegador. Esses dados não são enviados ao servidor. O registro é removido na tentativa de restauração ou ao fechar a aba; posições com mais de uma hora não são restauradas.",
      ] },
      { heading: "Endereço IP", body: ["Para evitar abuso, o servidor limita requisições por endereço IPv4 ou bloco de endereços IPv6. As entradas ficam na memória do servidor até a limpeza por limite de capacidade ou o reinício do processo. Não são gravadas no banco de dados."] },
      { heading: "Cópias de segurança", body: ["O banco de dados tem uma cópia de segurança diária, guardada por 7 dias no próprio servidor. Por isso, um dado apagado, como o endereço depois do cancelamento, pode continuar nessas cópias por até 7 dias. Elas servem só para recuperar o serviço depois de uma falha, e só o mantenedor tem acesso a elas. Se uma dessas cópias for restaurada, tentamos apagar de novo, antes de qualquer envio, o que foi apagado depois dela. Para isso, o registro do servidor guarda por até 7 dias um código derivado do endereço. O código não mostra o endereço, mas quem tem a chave do servidor consegue conferir se um endereço conhecido aparece nele. Em casos raros, como uma falha do servidor logo depois da exclusão, esse registro pode se perder. A empresa de hospedagem também pode guardar cópias do servidor inteiro, e um dado apagado pode ficar nelas pelo prazo do plano contratado; restaurar uma delas não refaz as exclusões feitas depois dela."] },
      { heading: "Links para outros sites", body: ["Ao abrir a fonte original de uma publicação, você vai para outro site, com a política de privacidade dele."] },
      { heading: "Seus direitos", body: [`Pela Lei Geral de Proteção de Dados (LGPD), você pode pedir informações sobre o tratamento dos seus dados. Escreva para ${legalContact}.`] },
    ],
  },
  en: {
    title: "Privacy Policy",
    intro: "Acelera News is an open-source project maintained by Bryan Pinheiro. This page explains what data the site uses and why.",
    sections: [
      { heading: "No account and no trackers", body: ["Reading is open and needs no sign-up. The site uses no analytics, advertising, pixels or tracking cookies."] },
      { heading: "Newsletter", body: ["The weekly newsletter is optional and needs no account. To subscribe, you give your email address and confirm through the link we send; each edition has an unsubscribe link. We keep the address, the consent date and the subscription status.", "Unconfirmed subscriptions are erased after 7 days. Unsubscribing erases the address immediately. Technical records without the address remain for up to 90 days to prevent duplicates and investigate failures. They include a pseudonymous recipient key, status and delivery identifier; they are not anonymous data.", "Emails are sent through Resend, which receives the address and the message. Resend keeps email content and delivery logs for 30 days, in the United States. It does not delete a sent email before then, except on an erasure request we forward to it. A message already being processed may arrive after unsubscribing. We use no open pixels or click tracking."] },
      { heading: "What stays in your browser", body: [
        "A cookie named acelera-news-language stores the interface language you chose, for up to one year. It does not identify you and only serves to show the site in the right language.",
        "The light, dark or system theme is saved in your browser's local storage and is not sent to the server.",
        "To restore reading after a site update, the tab may save the page URL, scroll position and timestamp in browser session storage. This data is not sent to the server. The record is removed on a restoration attempt or when the tab closes; positions older than one hour are not restored.",
      ] },
      { heading: "IP address", body: ["To prevent abuse, the server limits requests by IPv4 address or IPv6 address block. Entries stay in server memory until capacity cleanup or a process restart. They are not written to the database."] },
      { heading: "Backups", body: ["The database has a daily backup, kept for 7 days on the server itself. Erased data, such as an address after unsubscribing, can therefore remain in these copies for up to 7 days. They are used only to recover the service after a failure, and only the maintainer can access them. If one of these backups is restored, we try to erase again, before any email is sent, whatever was erased after it. For that, the server log keeps for up to 7 days a code derived from the address. The code does not show the address, but whoever holds the server's key can check whether a known address appears in it. In rare cases, such as a server failure right after the erasure, that record can be lost. The hosting company may also keep copies of the whole server, and erased data can remain in them for the period of the contracted plan; restoring one of those does not redo the erasures made after it."] },
      { heading: "Links to other sites", body: ["When you open a publication's original source, you go to another site, under its own privacy policy."] },
      { heading: "Your rights", body: [`Under Brazil's General Data Protection Law (LGPD), you can ask how your data is handled. Write to ${legalContact}.`] },
    ],
  },
  es: {
    title: "Política de Privacidad",
    intro: "Acelera News es un proyecto de código abierto mantenido por Bryan Pinheiro. Esta página explica qué datos usa el sitio y por qué.",
    sections: [
      { heading: "Sin cuenta y sin rastreadores", body: ["La lectura es abierta y no pide registro. El sitio no usa herramientas de análisis, publicidad, píxeles ni cookies de seguimiento."] },
      { heading: "Newsletter", body: ["La newsletter semanal es opcional y no pide cuenta. Para suscribirte, indicas tu correo y confirmas con el enlace que enviamos; cada edición trae un enlace para cancelar. Guardamos la dirección, la fecha del consentimiento y el estado de la suscripción.", "Las inscripciones sin confirmar se borran a los 7 días. Al cancelar, se borra la dirección de inmediato. Los registros técnicos sin la dirección se conservan hasta 90 días para evitar duplicados e investigar fallos. Incluyen una clave seudónima del destinatario, estado e identificador del envío; no son datos anónimos.", "Los correos se envían con Resend, que recibe la dirección y el mensaje. Resend guarda el contenido de los correos y los registros de envío durante 30 días, en Estados Unidos. No borra un correo enviado antes de ese plazo, salvo por una solicitud de supresión que le reenviamos. Puede llegar un mensaje que ya esté procesándose al cancelar. No usamos píxeles de apertura ni seguimiento de clics."] },
      { heading: "Lo que queda en tu navegador", body: [
        "Una cookie llamada acelera-news-language guarda el idioma de la interfaz que elegiste, hasta por un año. No te identifica y solo sirve para mostrar el sitio en el idioma correcto.",
        "El tema claro, oscuro o del sistema se guarda en el almacenamiento local de tu navegador y no se envía al servidor.",
        "Para restaurar la lectura después de una actualización del sitio, la pestaña puede guardar la URL, la posición de desplazamiento y la fecha en el almacenamiento de sesión del navegador. Estos datos no se envían al servidor. El registro se elimina al intentar la restauración o al cerrar la pestaña; no se restauran posiciones de más de una hora.",
      ] },
      { heading: "Dirección IP", body: ["Para evitar abusos, el servidor limita solicitudes por dirección IPv4 o bloque de direcciones IPv6. Las entradas permanecen en la memoria del servidor hasta la limpieza por capacidad o el reinicio del proceso. No se guardan en la base de datos."] },
      { heading: "Copias de seguridad", body: ["La base de datos tiene una copia de seguridad diaria, guardada durante 7 días en el propio servidor. Por eso, un dato borrado, como la dirección después de cancelar, puede seguir en esas copias hasta 7 días. Solo sirven para recuperar el servicio después de una falla, y solo el responsable tiene acceso a ellas. Si se restaura una de esas copias, intentamos borrar de nuevo, antes de cualquier envío, lo que se borró después de ella. Para eso, el registro del servidor guarda durante hasta 7 días un código derivado de la dirección. El código no muestra la dirección, pero quien tiene la clave del servidor puede comprobar si una dirección conocida aparece en él. En casos raros, como una falla del servidor justo después del borrado, ese registro puede perderse. La empresa de alojamiento también puede guardar copias del servidor completo, y un dato borrado puede seguir en ellas durante el plazo del plan contratado; restaurar una de ellas no rehace los borrados hechos después."] },
      { heading: "Enlaces a otros sitios", body: ["Al abrir la fuente original de una publicación, vas a otro sitio, con su propia política de privacidad."] },
      { heading: "Tus derechos", body: [`Según la Ley General de Protección de Datos de Brasil (LGPD), puedes pedir información sobre el tratamiento de tus datos. Escribe a ${legalContact}.`] },
    ],
  },
};

export const terms: Record<Locale, LegalPage> = {
  "pt-BR": {
    title: "Termos de Uso",
    intro: "Ao usar o Acelera News, você concorda com estes termos. Eles são curtos porque o uso é simples: ler, sem conta e sem custo.",
    sections: [
      { heading: "O que é o serviço", body: ["O Acelera News reúne notícias e pesquisas de tecnologia publicadas por outras fontes, com título, resumo disponível e link para o original. Muitas publicações também trazem um texto escrito por IA: a notícia recontada ou a explicação de um paper ou alerta de segurança. O uso é gratuito."] },
      { heading: "Conteúdo de terceiros", body: ["Títulos, resumos e abstracts pertencem às fontes originais e são exibidos conforme a permissão de cada uma. A fonte, a data e o link original acompanham cada publicação."] },
      { heading: "Textos escritos por IA", body: [`Os textos completos e as explicações são escritos por IA, a partir das páginas que ela leu. Eles são identificados como texto gerado por IA e trazem o link de cada página usada. O texto completo lido para escrever é processado temporariamente e não é guardado; título, resumo e registro da fonte ficam armazenados. A IA reescreve com as próprias palavras, e um controle recusa trechos longos copiados, mas isso não garante que toda frase seja original. A IA pode errar ou omitir detalhes: a fonte original é a referência. Se você publica uma das fontes e não quer esses textos, escreva para ${legalContact} e eles deixam de aparecer.`] },
      { heading: "Checagem e traduções", body: ["As notícias passam por uma checagem automática antes de serem publicadas, e as traduções são feitas por IA e identificadas. As duas reduzem erros, mas não garantem que tudo esteja correto. Confira a fonte original antes de tomar decisões com base em uma publicação."] },
      { heading: "Uso aceitável", body: ["Não use o site para sobrecarregar o serviço, contornar os limites de acesso ou coletar o conteúdo em massa. O servidor limita requisições excessivas."] },
      { heading: "Código aberto e marcas", body: ["O código do Acelera News é aberto sob a licença MIT. Artigos, fontes tipográficas e marcas de terceiros mantêm os seus próprios direitos. O projeto é feito para a comunidade AceleraDev, sem aval oficial dela."] },
      { heading: "Disponibilidade e mudanças", body: [`O serviço é oferecido como está, sem garantia de disponibilidade contínua. Estes termos podem mudar, e a data abaixo mostra a última atualização. Dúvidas: ${legalContact}.`] },
    ],
  },
  en: {
    title: "Terms of Use",
    intro: "By using Acelera News, you agree to these terms. They are short because use is simple: read, with no account and no cost.",
    sections: [
      { heading: "What the service is", body: ["Acelera News gathers technology news and research published by other sources, with the title, the available summary and a link to the original. Many publications also carry an AI-written text: the story retold, or an explanation of a paper or security advisory. Use is free."] },
      { heading: "Third-party content", body: ["Titles, summaries and abstracts belong to the original sources and are shown according to each source's permission. The source, date and original link accompany every publication."] },
      { heading: "AI-written texts", body: [`Full texts and explanations are written by AI, from the pages it read. They are labeled as AI-generated and link every page used. The full text read to write it is processed temporarily and not stored; the source's title, summary and record are stored. The AI rewrites in its own words and a check refuses long copied passages, but that does not guarantee every sentence is original. The AI can make mistakes or leave out details: the original source is the reference. If you publish one of the sources and do not want these texts, write to ${legalContact} and they will stop appearing.`] },
      { heading: "Checking and translations", body: ["News items go through an automatic check before publication, and translations are made by AI and labeled. Both reduce errors but do not guarantee that everything is correct. Check the original source before making decisions based on a publication."] },
      { heading: "Acceptable use", body: ["Do not use the site to overload the service, bypass access limits or collect content in bulk. The server limits excessive requests."] },
      { heading: "Open source and trademarks", body: ["The Acelera News code is open source under the MIT license. Third-party articles, fonts and trademarks keep their own rights. The project is made for the AceleraDev community, without its official endorsement."] },
      { heading: "Availability and changes", body: [`The service is provided as is, with no guarantee of continuous availability. These terms may change, and the date below shows the latest update. Questions: ${legalContact}.`] },
    ],
  },
  es: {
    title: "Términos de Uso",
    intro: "Al usar Acelera News, aceptas estos términos. Son breves porque el uso es simple: leer, sin cuenta y sin costo.",
    sections: [
      { heading: "Qué es el servicio", body: ["Acelera News reúne noticias e investigaciones de tecnología publicadas por otras fuentes, con el título, el resumen disponible y un enlace al original. Muchas publicaciones también incluyen un texto escrito por IA: la noticia contada de nuevo o la explicación de un paper o alerta de seguridad. El uso es gratuito."] },
      { heading: "Contenido de terceros", body: ["Los títulos, resúmenes y abstracts pertenecen a las fuentes originales y se muestran según el permiso de cada una. La fuente, la fecha y el enlace original acompañan cada publicación."] },
      { heading: "Textos escritos por IA", body: [`Los textos completos y las explicaciones los escribe la IA, a partir de las páginas que leyó. Se identifican como texto generado por IA e incluyen el enlace de cada página usada. El texto completo leído para escribir se procesa temporalmente y no se guarda; el título, el resumen y el registro de la fuente quedan almacenados. La IA reescribe con sus propias palabras y un control rechaza fragmentos largos copiados, pero eso no garantiza que cada frase sea original. La IA puede equivocarse u omitir detalles: la fuente original es la referencia. Si publicas una de las fuentes y no quieres estos textos, escribe a ${legalContact} y dejarán de aparecer.`] },
      { heading: "Verificación y traducciones", body: ["Las noticias pasan por una verificación automática antes de publicarse, y las traducciones las hace la IA y se identifican. Ambas reducen errores, pero no garantizan que todo sea correcto. Consulta la fuente original antes de tomar decisiones basadas en una publicación."] },
      { heading: "Uso aceptable", body: ["No uses el sitio para sobrecargar el servicio, eludir los límites de acceso o recopilar contenido de forma masiva. El servidor limita las solicitudes excesivas."] },
      { heading: "Código abierto y marcas", body: ["El código de Acelera News es abierto bajo la licencia MIT. Los artículos, tipografías y marcas de terceros conservan sus propios derechos. El proyecto está hecho para la comunidad AceleraDev, sin su aval oficial."] },
      { heading: "Disponibilidad y cambios", body: [`El servicio se ofrece tal cual, sin garantía de disponibilidad continua. Estos términos pueden cambiar, y la fecha de abajo muestra la última actualización. Dudas: ${legalContact}.`] },
    ],
  },
};

// Shown only while accounts are enabled (ACCOUNT_WEB_ORIGIN): it replaces the
// "no account" statement and follows the newsletter section (#238).
const accountPrivacy: Record<Locale, { opening: Section; account: Section; closed: string }> = {
  "pt-BR": {
    opening: { heading: "Leitura aberta e sem rastreadores", body: ["A leitura é aberta e não pede cadastro; a conta é opcional. O site não usa ferramentas de análise, publicidade, pixels nem cookies de rastreamento."] },
    closed: `O cadastro e a página da conta estão fechados no momento. As contas já criadas continuam guardadas como descrito aqui, e sessões antigas deixam de valer em até 7 dias. Para excluir uma conta, escreva para ${legalContact}.`,
    account: { heading: "Conta opcional", body: [
      "Para criar uma conta, você informa seu e-mail, confirma pelo link que enviamos e escolhe a senha nesse momento. Guardamos o endereço, a data da confirmação e a senha apenas como hash Argon2id com sal, nunca a senha em si. A conta e as sessões não guardam o endereço IP nem o navegador; o IP só é usado por pouco tempo para limitar abusos, como explicado em “Endereço IP”.",
      "Ao entrar, o navegador recebe o cookie __Host-acelera-session, que só o servidor lê, por até 7 dias. O servidor guarda apenas um hash desse código. A sessão termina quando você sai, após 24 horas sem uso ou 7 dias depois da entrada. Sessões e códigos vencidos são apagados a cada hora.",
      "Os links de confirmação e de nova senha valem 30 e 15 minutos e são enviados pelo Resend, nas mesmas condições da newsletter.",
      "Quando você escolhe uma senha, verificamos se ela aparece em vazamentos conhecidos pelo serviço Have I Been Pwned. Só os 5 primeiros caracteres de um hash SHA-1 da senha saem do servidor; a senha, não.",
      "Você pode excluir a conta na própria página, com a senha atual. A conta, as sessões e os códigos são apagados na hora e, se você quiser, a inscrição na newsletter é cancelada junto.",
    ] },
  },
  en: {
    opening: { heading: "Open reading and no trackers", body: ["Reading is open and needs no sign-up; an account is optional. The site uses no analytics, advertising, pixels or tracking cookies."] },
    closed: `Sign-up and the account page are closed at the moment. Accounts already created remain stored as described here, and old sessions stop working within 7 days. To delete an account, write to ${legalContact}.`,
    account: { heading: "Optional account", body: [
      "To create an account, you give your email address, confirm through the link we send and choose your password at that point. We keep the address, the confirmation date and the password only as a salted Argon2id hash, never the password itself. The account and its sessions do not store the IP address or the browser; the IP is only used briefly to limit abuse, as explained under “IP address”.",
      "When you sign in, the browser receives the __Host-acelera-session cookie, which only the server reads, for up to 7 days. The server keeps only a hash of that code. The session ends when you sign out, after 24 hours without use or 7 days after signing in. Expired sessions and codes are erased every hour.",
      "Confirmation and new-password links last 30 and 15 minutes and are sent through Resend, under the same conditions as the newsletter.",
      "When you choose a password, we check whether it appears in known breaches through the Have I Been Pwned service. Only the first 5 characters of a SHA-1 hash of the password leave the server; the password does not.",
      "You can delete the account on its own page, with your current password. The account, sessions and codes are erased at once and, if you wish, the newsletter subscription is canceled with them.",
    ] },
  },
  es: {
    opening: { heading: "Lectura abierta y sin rastreadores", body: ["La lectura es abierta y no pide registro; la cuenta es opcional. El sitio no usa herramientas de análisis, publicidad, píxeles ni cookies de rastreo."] },
    closed: `El registro y la página de la cuenta están cerrados por ahora. Las cuentas ya creadas siguen guardadas como se describe aquí, y las sesiones antiguas dejan de valer en hasta 7 días. Para eliminar una cuenta, escribe a ${legalContact}.`,
    account: { heading: "Cuenta opcional", body: [
      "Para crear una cuenta, indicas tu correo, confirmas con el enlace que enviamos y eliges la contraseña en ese momento. Guardamos la dirección, la fecha de confirmación y la contraseña solo como hash Argon2id con sal, nunca la contraseña en sí. La cuenta y las sesiones no guardan la dirección IP ni el navegador; la IP solo se usa por poco tiempo para limitar abusos, como se explica en “Dirección IP”.",
      "Al entrar, el navegador recibe la cookie __Host-acelera-session, que solo lee el servidor, durante hasta 7 días. El servidor guarda solo un hash de ese código. La sesión termina cuando sales, tras 24 horas sin uso o 7 días después de entrar. Las sesiones y los códigos vencidos se borran cada hora.",
      "Los enlaces de confirmación y de nueva contraseña valen 30 y 15 minutos y se envían por Resend, en las mismas condiciones que la newsletter.",
      "Cuando eliges una contraseña, comprobamos si aparece en filtraciones conocidas mediante el servicio Have I Been Pwned. Solo los 5 primeros caracteres de un hash SHA-1 de la contraseña salen del servidor; la contraseña, no.",
      "Puedes eliminar la cuenta en su propia página, con tu contraseña actual. La cuenta, las sesiones y los códigos se borran en el momento y, si quieres, la suscripción a la newsletter se cancela con ellos.",
    ] },
  },
};

/**
 * Whether the deployment handles account data: "none" before accounts ever
 * opened, "open" while the account page is enabled, and "closed" when it was
 * turned off but accounts are still stored (ACCOUNT_DATA_RETAINED).
 */
export type AccountPrivacy = "none" | "open" | "closed";

export function accountPrivacyState(origin: string | null, retained: string | undefined): AccountPrivacy {
  if (origin) return "open";
  return retained === "1" ? "closed" : "none";
}

/** The privacy policy for the current deployment. */
export function privacyPolicy(locale: Locale, accounts: AccountPrivacy): LegalPage {
  const page = privacy[locale];
  if (accounts === "none") return page;
  const { opening, account, closed } = accountPrivacy[locale];
  const section = accounts === "closed" ? { ...account, body: [closed, ...account.body] } : account;
  const [, newsletter, ...rest] = page.sections;
  return { ...page, sections: [opening, newsletter, section, ...rest] };
}
