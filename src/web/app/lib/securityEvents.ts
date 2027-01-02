import type { RankedList } from './stats'

/** Totals of all kept events. Severities and actions count events, the lists count requests */
export interface EventSummary {
  Events: number
  Requests: number
  /** Events of the last 24 hours */
  Recent: number
  Since: string
  Severities: Record<string, number>
  Actions: Record<string, number>
  Rules: RankedList
  Clients: RankedList
  Hosts: RankedList
}

/** A detection, or several equal ones of a client. See src/mod/dynamicproxy/secevents */
export interface SecurityEvent {
  ID: number
  FirstSeen: string
  LastSeen: string
  Type: string
  Severity: string
  Action: string
  Rule: string
  Detail: string
  IP: string
  Country: string
  Method: string
  Host: string
  Path: string
  UserAgent: string
  Count: number
  /** The latest requests, the last one first. Missing in events of older versions */
  Samples?: EventSample[]
}

export interface EventSample {
  Time: string
  Method: string
  Path: string
  UserAgent: string
  Detail: string
  Request?: { Protocol?: string, TLS?: string, Connected?: string, Query?: string, Headers?: { Name: string, Value: string }[], Body?: string }
  Response?: { StatusCode: number, ContentType: string, Size: number, Upstream: string, Duration: number, Headers?: { Name: string, Value: string }[] }
  Findings?: { Rule: string, Message: string, Location: string, Match?: string, Hidden?: boolean }[]
}

/** What a language model said about an event. See src/mod/eventai */
export interface EventAnalysis {
  Verdict: string
  Outcome: string
  Summary: string
  Evidence: string[] | null
  Steps: string[] | null
  Model: string
  Time: string
  /** Requests of the event at that time */
  Count: number
}

export const verdicts: Record<string, { label: string, variant: 'destructive' | 'warning' | 'success' | 'secondary' }> = {
  attack: { label: 'Attack', variant: 'destructive' },
  suspicious: { label: 'Suspicious', variant: 'warning' },
  false_positive: { label: 'Probably a false positive', variant: 'success' },
  unclear: { label: 'Unclear', variant: 'secondary' },
}
export const outcomes: Record<string, string> = { stopped: 'Stopped', probably_failed: 'Probably failed', possibly_succeeded: 'May have worked', unknown: 'Outcome unknown' }

export const types: Record<string, string> = { waf: 'WAF rule', exploit: 'Exploit check', scan: 'Scan', ratelimit: 'Rate limit', threat: 'Threat', dataleak: 'Data leak' }
export const severities: Record<string, string> = { high: 'High', medium: 'Medium', low: 'Low' }
export const actions: Record<string, string> = { blocked: 'Blocked', banned: 'Banned', preview: 'Preview only' }

export function severityVariant(severity: string) {
  return severity === 'high' ? 'destructive' : severity === 'medium' ? 'warning' : 'info'
}

/** Splits a part of a request at the texts that matched. There they can be encoded */
export function markText(text: string, marks: string[]) {
  const forms = new Set<string>()
  for (const mark of marks) {
    // Long values are shortened
    const value = mark.replace(/^\.\.\.|\.\.\.$/g, '')
    if (value.length < 3) continue
    let encoded = value
    try {
      encoded = encodeURIComponent(value)
    }
    catch {
      // Half of a character
    }
    for (const form of [value, encoded, encoded.replaceAll('\'', '%27'), JSON.stringify(value).slice(1, -1)]) {
      forms.add(form).add(form.replaceAll('%20', '+')).add(form.replaceAll(' ', '+')).add(form.replaceAll(' ', '%20'))
    }
  }
  if (!forms.size) return [{ text, marked: false }]
  const pattern = [...forms].sort((a, b) => b.length - a.length).map(form => form.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')).join('|')
  return text.split(new RegExp(`(${pattern})`, 'gi')).map((part, index) => ({ text: part, marked: index % 2 === 1 })).filter(part => part.text)
}

/** What a detection means and what to look at, by Rule for threat detection and by Type for the rest */
const explanations: Record<string, { meaning: string, check: string, impact?: string, cwe?: number }> = {
  'Local file inclusion': { meaning: 'The client tried to read a file of the server, such as /etc/passwd, through a path in the request.', check: 'See if the application opens files with a name from this field. It should only accept names from a fixed list.', impact: 'Reads passwords, keys and source code from the upstream. Together with a file upload it can run code.', cwe: 22 },
  'Remote file inclusion': { meaning: 'The client tried to make the application load a file from another server.', check: 'See if the application loads addresses from this field. It should only accept known addresses.', impact: 'Runs code of the attacker on the upstream.', cwe: 98 },
  'Remote command execution': { meaning: 'The request contains shell commands or paths of system files, to run commands on the server.', check: 'See if the value of this field ends up in a shell command. Look for unknown processes and files on the upstream.', impact: 'Full control of the upstream, with the rights of the application.', cwe: 78 },
  'PHP injection': { meaning: 'The request contains PHP code or functions, to run them on the server.', check: 'Not a risk if the upstream does not use PHP. Otherwise see if the field is evaluated or saved to a file.', impact: 'Runs PHP code of the attacker on the upstream.', cwe: 94 },
  'Code injection or SSRF': { meaning: 'The request contains code or an internal address, to run it on the server or to reach internal services.', check: 'See if the application evaluates this field or opens addresses from it.', impact: 'Runs code on the upstream, or reaches databases and cloud credentials in the internal network.', cwe: 94 },
  'Cross-site scripting': { meaning: 'The request contains HTML or JavaScript that could run in the browser of another user.', check: 'See if the value is shown on a page or saved, and if it is escaped there.', impact: 'Takes over the session of other users, also of administrators.', cwe: 79 },
  'SQL injection': { meaning: 'The request contains SQL, to read or change the database or to log in without a password.', check: 'See if the query that uses this field has bound parameters. Look for a longer response time and SQL errors at the same time.', impact: 'Reads, changes or deletes the whole database, or logs in as another user.', cwe: 89 },
  'Java attack': { meaning: 'The request contains a Java exploit, such as Log4Shell.', check: 'Not a risk if the upstream does not use Java. Otherwise check the versions of Log4j, Spring and Struts.', impact: 'Full control of the upstream, with the rights of the application.', cwe: 502 },
  'Server information leak': { meaning: 'The response shows a directory listing or internal details of the server.', check: 'Turn off directory listings on the upstream, and see which files were visible.', impact: 'Visitors can find backups, configuration and other files that are not linked.', cwe: 548 },
  'SQL error leak': { meaning: 'The response shows an error of the database. This tells attackers how to build an SQL injection.', check: 'Turn off error details in production. Check the request for an injection, as it caused an invalid query.', impact: 'Shows names of tables and the database in use, and that the input reaches the query.', cwe: 209 },
  'Java error leak': { meaning: 'The response shows an error of a Java application.', check: 'Turn off error details in production, and find the cause in the log of the application.', impact: 'Shows class names, versions and paths, to find a known weak spot.', cwe: 209 },
  'PHP error leak': { meaning: 'The response shows an error or the source code of a PHP application.', check: 'Turn off display_errors, and find the cause in the log of the application.', impact: 'Shows paths and source code, sometimes with passwords.', cwe: 209 },
  'IIS error leak': { meaning: 'The response shows an error of IIS or ASP.NET.', check: 'Turn on custom errors, and find the cause in the log of the application.', impact: 'Shows paths and versions, to find a known weak spot.', cwe: 209 },
  'Ruby error leak': { meaning: 'The response shows an error or the source code of a Ruby application.', check: 'Turn off error details in production, and find the cause in the log of the application.', impact: 'Shows paths and versions, to find a known weak spot.', cwe: 209 },
  'Web shell': { meaning: 'The response looks like a web shell, a page to control the server that attackers leave behind.', check: 'Open the file of this path on the upstream now. If nobody knows it, treat the server as compromised.', impact: 'Somebody may already control the upstream.', cwe: 506 },
  'Private key': { meaning: 'The response contains a private key.', check: 'Remove the file from the site and replace the key, as it was already sent to a client.', impact: 'Whoever has the key can pose as your server or log in with it.', cwe: 522 },
  'AWS access key': { meaning: 'The response contains the ID of an AWS access key.', check: 'See if the secret of the key is in the same response. If so, deactivate the key in AWS.', impact: 'With the matching secret, access to your AWS account.', cwe: 522 },
  'Payment card number': { meaning: 'The response contains a number that looks like a payment card.', check: 'Compare the last digits. Shipment and order numbers can look the same, exclude the rule if that is the case.', impact: 'Card data of customers is exposed, which has to be reported under PCI DSS.', cwe: 359 },
  waf: { meaning: 'The request matched a WAF rule of this host.', check: 'Compare the request with the expression of the rule.' },
  exploit: { meaning: 'The request matched the common exploits, or came from a blocked bot.', check: 'Usually an automated scan. Only a concern if the client also got answers from other pages.' },
  scan: { meaning: 'The client looked for weak spots, for example by asking for many pages that do not exist.', check: 'See which paths it asked for, and if one of them exists on your site.' },
  ratelimit: { meaning: 'The client sent more requests than the rate limit allows.', check: 'If it is a normal user or your own service, raise the limit or add an exception.' },
}

export function explain(event: SecurityEvent) {
  return explanations[event.Rule] ?? explanations[event.Type]
}

/** How far a request got, from the answer of the upstream */
export function assess(event: SecurityEvent, sample?: EventSample): { level: 'destructive' | 'warning' | 'info', title: string, text: string } | undefined {
  if (event.Action === 'blocked') return { level: 'info', title: 'Blocked', text: 'The request did not reach the upstream.' }
  if (!['threat', 'dataleak'].includes(event.Type) || !sample) return undefined
  const status = sample.Response?.StatusCode
  if (event.Type === 'dataleak') return { level: event.Severity === 'high' ? 'destructive' : 'warning', title: 'Sent to the client', text: 'Nothing was blocked, so the client received this response.' }
  // An answer to a login or upload that sets a cookie can be a new session
  if (status && status < 400 && sample.Method === 'POST' && sample.Response?.Headers?.some(header => header.Name === 'Set-Cookie')) {
    return { level: 'destructive', title: `Got a cookie (${status})`, text: 'The upstream answered with a new cookie. If this is a login, check if the client is logged in now, and end its session.' }
  }
  if (!status) return { level: 'info', title: 'No answer from the upstream', text: 'The request was answered by Connector, or the upstream could not be reached.' }
  if (status >= 500) return { level: 'destructive', title: `Caused an error (${status})`, text: 'The upstream failed on this request. The attack may have reached vulnerable code, so check the log of the application at this time.' }
  if (status >= 400) return { level: 'info', title: `Probably failed (${status})`, text: 'The upstream rejected the request or did not find the page.' }
  if (status >= 300) return { level: 'warning', title: `Redirected (${status})`, text: 'The upstream sent the client to another page. After a login form this can mean that the login worked.' }
  return { level: 'warning', title: `Answered normally (${status})`, text: 'This does not prove that the attack worked, many pages ignore unknown values. Send the request again without the marked part: if the response differs, the value has an effect.' }
}
