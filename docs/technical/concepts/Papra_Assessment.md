---
title: Papra Assessment
summary: First look at Papra for containerised document management
updated: 2025-07-02
---

# Papra for Document Management

Fluttering through the digital grove, we spotted Papra, a minimalist archiving platform released under the AGPLv3. Its README describes it as a "Minimalistic document management and archiving platform." Running Papra in its own Docker container keeps the license terms intact while allowing our API to interact over HTTP.

Key points:
- Source code: <https://github.com/papra-hq/papra>
- License: GNU Affero General Public License v3.0
- Container friendly: official Dockerfile in the repo

### License Notes

The AGPLv3 applies when users interact with the program over a network. The FSF's
[AGPL FAQ](https://www.gnu.org/licenses/gpl-faq.en.html#AGPLv3InteractingRemotely)
states that a program "expressly designed to accept user requests and send
responses over a network" meets this requirement. A further
[answer](https://www.gnu.org/licenses/gpl-faq.en.html#AGPLv3ServerAsUser)
clarifies that the code must offer its source to "all users interacting with it
remotely through a computer network." In practice this means we must provide the
unmodified Papra source (or a link to it) to anyone accessing our instance.

Running Papra in its own container and interfacing via HTTP keeps our main code
outside the AGPL scope. This separation is generally considered "mere
aggregation," though legal review is advised before deployment.

### Legal References

- **AGPL v3 Section 13** requires that modified versions "offer all users interacting with it remotely" an easy way to obtain the source. See the [OSI copy of the license](https://opensource.org/licenses/AGPL-3.0).
- The FSF's [Aggregate Containers FAQ](https://www.gnu.org/licenses/gpl-faq.en.html#AggregateContainers) explains that containerisation does not change the analysis of whether two pieces of software form one combined work.
- The [Server as User](https://www.gnu.org/licenses/gpl-faq.en.html#AGPLv3ServerAsUser) entry notes that any program accessed over a network must provide its source to those users.


## Takeaway

Papra looks promising for lightweight document storage. With clear network separation and license compliance, integrating it should be feasible.
