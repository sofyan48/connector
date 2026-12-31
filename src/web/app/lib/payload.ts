/** Explains what the text of an attack tries to do, so nobody has to know every shell command */

export interface PayloadPart { text: string, meaning: string }

const commands: Record<string, string> = {
  'cat|less|more|head|tail|tac|nl|type': 'Prints a file',
  'ls|dir|find|tree': 'Lists files',
  'id|whoami|groups': 'Shows which user the application runs as. Often the first test if commands work',
  'uname|hostname|ver|systeminfo|lscpu': 'Shows the system and its version',
  'env|printenv|set': 'Prints the environment variables, which often contain passwords and keys',
  'ps|tasklist|top': 'Lists the running processes',
  'ifconfig|ipconfig|ip|netstat|ss|arp': 'Shows the network, to find more targets',
  'ping|nslookup|dig|host': 'Contacts a server, to find out if commands work without seeing their output',
  'sleep|timeout': 'Waits, to find out from the response time if commands work',
  'curl|wget|fetch|certutil|bitsadmin|tftp|ftp|scp': 'Downloads a file or sends data to a server',
  'nc|ncat|netcat|socat|telnet': 'Opens a connection to another machine, often to control the server from there',
  'sh|bash|zsh|dash|ksh|busybox|cmd|cmd\\.exe': 'Starts a shell, which runs the commands or the script given to it',
  'powershell|powershell\\.exe|pwsh': 'Starts PowerShell',
  'python|python2|python3|perl|ruby|php|node|lua': 'Runs a script in a programming language',
  'chmod|chown': 'Changes the rights of a file, for example to run it',
  'rm|del|rmdir|shred': 'Deletes files',
  'cp|mv|dd|tee|touch': 'Writes, copies or moves files',
  'echo|printf': 'Prints a text. Used to test if commands work, or to write a file',
  'crontab|at|schtasks|systemctl|service': 'Changes what runs regularly or at the start, to stay on the server',
  'kill|pkill|killall': 'Stops processes, for example protections or other malware',
  'useradd|adduser|passwd|net|su|sudo': 'Changes users or gets more rights',
  'nohup|setsid|eval|exec|xargs|base64': 'Runs or decodes other commands',
}
const names = Object.entries(commands).map(([name, meaning]) => ({ name: new RegExp(`^(?:${name})$`, 'i'), meaning }))

const patterns: { pattern: RegExp, meaning: string }[] = [
  { pattern: /\/dev\/(?:tcp|udp)\/[\w.:-]+\/\d+/gi, meaning: 'Reverse shell: connects to this address and port, so the attacker can control the server from there' },
  { pattern: /\|\s*(?:sudo\s+)?(?:\/(?:usr\/)?bin\/)?(?:ba|z|da)?sh\b/gi, meaning: 'Runs the output of the command before it as a script' },
  { pattern: /\(\)\s*\{\s*:?;?\s*\}\s*;?/g, meaning: 'Shellshock (CVE-2014-6271), runs commands on servers with an old Bash' },
  { pattern: /\$\{jndi:[^}\s]*\}?/gi, meaning: 'Log4Shell (CVE-2021-44228), makes Java load code from this address' },
  { pattern: /\$\{IFS\}|\$IFS/g, meaning: 'Stands for a space, to get past filters' },
  { pattern: /169\.254\.169\.254|metadata\.google\.internal/gi, meaning: 'Metadata service of cloud servers, which gives out credentials' },
  { pattern: /(?:\/|\b)etc\/(?:passwd|group)\b/gi, meaning: 'List of the system users. Harmless itself, used to test if files can be read' },
  { pattern: /(?:\/|\b)etc\/shadow\b/gi, meaning: 'Password hashes of the system users' },
  { pattern: /[\w./~-]*(?:\.env|\.aws\/credentials|\.ssh\/[\w.]+|wp-config\.php|\.git\/config)\b/gi, meaning: 'File with passwords or keys' },
  { pattern: /(?:\/|\b)proc\/self\/\w+/gi, meaning: 'Data of the running application, such as its environment variables' },
  { pattern: /(?:\.\.[/\\]){1,}/g, meaning: 'Goes up in the folders, to leave the folder of the site' },
  { pattern: /\b(?:system|shell_exec|passthru|popen|proc_open|assert|eval)\s*\(/gi, meaning: 'Function that runs a command or code' },
  { pattern: /php:\/\/(?:input|filter)[^\s'"]*/gi, meaning: 'Makes PHP run the request body, or show its source code' },
  { pattern: /\bunion\b.{1,20}\bselect\b/gi, meaning: 'Adds data of other tables to the result' },
  { pattern: /\b(?:or|and)\b\s+(['"]?)(\w+)\1\s*=\s*\1\2/gi, meaning: 'Is always true, to get past a login or to read all rows' },
  { pattern: /\b(?:sleep|benchmark|pg_sleep)\s*\(|\bwaitfor\s+delay\b/gi, meaning: 'Makes the database wait, to find out from the response time if the injection works' },
  { pattern: /\b(?:drop|truncate)\s+table\b|\bdelete\s+from\b/gi, meaning: 'Deletes data of the database' },
  { pattern: /information_schema(?:\.\w+)?/gi, meaning: 'Lists the tables of the database' },
  { pattern: /<script\b[^>]*>?/gi, meaning: 'Runs JavaScript in the browser of whoever opens the page' },
  { pattern: /\bon(?:error|load|click|mouseover|focus)\s*=/gi, meaning: 'Runs JavaScript on an event, without a script tag' },
  { pattern: /document\.cookie/gi, meaning: 'Reads cookies, to take over the session' },
  { pattern: /\b(?:https?|ftp|ldaps?|rmi):\/\/[^\s'"<>|;)}]+/gi, meaning: 'Address in the attack. Do not open it, but search your logs for connections to it' },
]

/** Commands at the start, or after something that ends the one before. A script after sh -c is in quotes */
const command = /(^|[;&|`\n]|\$\(|-c\s+['"])\s*(?:\/(?:usr\/)?(?:local\/)?s?bin\/)?([a-z][\w.]*)(?![\w=./-])/gi

/** isCommand tells that the text is known to have commands, otherwise a word at its start is not one */
export function explainPayload(text: string, isCommand: boolean) {
  const found: (PayloadPart & { start: number })[] = []
  const add = (start: number, part: string, meaning: string) => {
    if (!found.some(item => item.text === part)) found.push({ start, text: part, meaning })
  }
  for (const match of text.matchAll(command)) {
    if (!match[1] && !isCommand) continue
    const name = names.find(item => item.name.test(match[2]!))
    if (name) add(match.index + match[0].length, match[2]!, name.meaning)
  }
  const hasCommand = found.length > 0
  for (const { pattern, meaning } of patterns) {
    for (const match of text.matchAll(pattern)) add(match.index, match[0].trim(), meaning)
  }
  // "| sh" already says what the shell does
  const parts = found.filter(part => !found.some(other => other !== part && other.text.startsWith('|') && other.text.endsWith(part.text) && other.start <= part.start && part.start <= other.start + other.text.length + 1))
  return { hasCommand, parts: parts.sort((a, b) => a.start - b.start).map(({ text, meaning }) => ({ text, meaning })), decoded: decodeScript(text) }
}

/** Scripts are often encoded to get past filters, e.g. echo ... | base64 -d | sh */
function decodeScript(text: string) {
  if (!/base64|\s-e(?:nc|ncodedcommand)?\s/i.test(text)) return undefined
  for (const [blob] of text.matchAll(/[A-Z0-9+/]{12,}={0,2}/gi)) {
    try {
      const bytes = Uint8Array.from(atob(blob.replace(/=+$/, '')), char => char.charCodeAt(0))
      // PowerShell uses UTF-16
      const script = new TextDecoder(bytes[1] === 0 ? 'utf-16le' : 'utf-8', { fatal: true }).decode(bytes)
      // eslint-disable-next-line no-control-regex
      if (!/[\x00-\x08\x0E-\x1F]/.test(script)) return script
    }
    catch {
      // Not Base64, e.g. a path
    }
  }
  return undefined
}
