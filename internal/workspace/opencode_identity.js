// utena: gives every shell command of this OpenCode agent its UTENA_AGENT_TOKEN.
// The server maps the session id to the agent; utena hook token asks it. A session the server does not know
// gets no token, and the command runs as it is.
import { execFileSync } from "node:child_process"

export default async () => ({
  "shell.env": async (input, output) => {
    if (!input.sessionID) return
    try {
      const token = execFileSync("utena", ["hook", "token", input.sessionID], {
        encoding: "utf8",
        stdio: ["ignore", "pipe", "ignore"],
      }).trim()
      if (token) output.env.UTENA_AGENT_TOKEN = token
    } catch (e) {
      // no token: the call is made without one
    }
  },
})
