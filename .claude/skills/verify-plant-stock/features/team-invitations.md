# Team invitations

Owners and Admins invite people to the nursery by email with a role. Plant Stock is invite-only: someone new
gets a Clerk sign-up link, and an existing user sees the invitation on their home page to accept or decline.
Pending invitations can be resent or revoked.

## Sub-features

- `team-members` lists members with a role picker per member.
- `team-invite` sends an invitation by email and role.
- `team-pending` lists pending invitations, with expired ones marked.
- `team-revoke` revokes a pending invitation.

## How to get to it (user POV)

- More → Team (phones), or the `Team` tab.
- URL `/orgs/<orgId>/team`.

## Driving it with verify

Preconditions:

- Baseline. Mailpit running at http://localhost:8025 to see the email (`doctor` says whether it is).

- **Members.** `page.goto(\`${app}/orgs/${orgId}/team\`)`. Heading `Team`; `Members` lists Plant Stock Verify
  with `Role for verify+clerk_test@example.com`.
- **Invite.** In `Invite someone`: `getByLabel('Email').fill('staff+clerk_test@example.com')`, pick a role with
  `getByLabel('Role')`, click `Send invitation`. Notice `Invitation sent to staff+clerk_test@example.com.`
  and the address is under `Pending invitations`.
- **Second view.** `api('GET', \`/api/orgs/${orgId}/invitations\`)` contains the address and role. With Mailpit up,
  `curl -s http://localhost:8025/api/v1/messages` shows the email.
- **Revoke.** Revoke it from `Pending invitations`; it disappears and the API list no longer has it.
- **Proof.** Shots of the form, the notice, and the pending list; the Mailpit message JSON if available.

## Gotchas

- Inviting a new address makes the app create a **Clerk invitation in the test instance**, which emails a real
  sign-up link from Clerk. Use `+clerk_test@example.com` addresses so nothing reaches a real inbox, and revoke
  afterwards.
- Without Mailpit, the app's own email fails to send; the invitation is still saved and an error is reported.
  Don't count that as a failed invite, but say email wasn't verified.
- Role options depend on what the inviter may manage; an Owner sees them all.
- The revoke button's text wasn't checked when this was written; confirm on the first drive and fix this file.
