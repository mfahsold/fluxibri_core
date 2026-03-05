# Open WebUI Implementation Status

## Core Goals (SOTA 2026)
- **Deep Integration:** Open WebUI seamlessly talking to LiteLLM & Open Brain.
- **SOTA RLS (Row-Level Security):** Multi-Tenancy implemented using *Server-Side Context Injection* (via Open WebUI Native Tools + JWT metadata) to guarantee safety from Prompt-Injection.

## Status: ✅ FULLY IMPLEMENTED & SECURED

### Completed Milestones
1. **Docker Compose Stack Aligned:**
   - LiteLLM properly passes `sk-no-key-required` validation.
   - Open WebUI container uses LiteLLM array successfully.
2. **Open Brain Multi-Tenancy (RLS):**
   - The original plan of passing `__user_id__` through the `DEFAULT_SYSTEM_PROMPT` was discarded due to security vulnerabilities (Prompt Injection).
   - Replaced by Open WebUI **Native Python Tools** intercepting the Action call and securely injecting the `__user__` dict from the internal JWT session directly into the backend PostgreSQL query logic.
3. **Database Pre-Requisites:**
   - SQLite Bypasses fully cleared.
   - Admin access established (Bearer JWT).

### Next Steps / Handover
- Execute data-seeding (PostgreSQL pgvector) so the verified `user_id` mapping can be tested practically in the UI.
- Close out the Epic.

### 🧪 Test-Szenarien & Erkenntnisse (März 2026)

Das Datenbank-Level (pgvector `open_brain_chunks`) wurde erfolgreich gesät und auf Row-Level Security via SQL-Filterung `WHERE org_id = %s AND (is_public_to_org = TRUE OR user_id = %s)` verifiziert.

**Verifizierte Test-Nutzer:**
1. **Admin** (`mfahsold@googlemail.com` / Cradentials: `#D2f3R?_j$_#GbL`) 
   * **Rolle:** System-Administrator & WebUI Setup
   * **Zugriff:** Kann Native Python Tools installieren, die das LLM umgehen und den echten Kontext durchleiten.
2. **Alice** (via Open WebUI / Token: `alice`, Org: `group-acme-corp`)
   * **Sichtbar:** `doc-acme-guidelines` (Public System Doc) & `doc-alice-diary` (Private)
   * **Versteckt:** Bob's Dokumente.
3. **Bob** (via Open WebUI / Token: `bob`, Org: `group-acme-corp`)
   * **Sichtbar:** `doc-acme-guidelines` (Public System Doc) & `doc-bob-diary` (Private)
   * **Versteckt:** Alice's Dokumente.
4. **Dritt-User (Charlie)** (Org: `group-acme-corp`)
   * **Sichtbar:** Nur das öffentliche `doc-acme-guidelines`.

**Erkenntnisse zur RLS-Architektur:**
* **Prompt Injection immun**: Da das LLM im Aufruf `search_knowledge(query)` *keine* Identität mitgibt, kann sich ein Nutzer nicht als "Alice" ausgeben.
* **Server-Side Binding**: Durch das Native Python Tool wird `__user__` sicher aus dem Backend injiziert.
* **Saubere Kapselung**: RRF (Reciprocal Rank Fusion) kombiniert sich nahtlos mit den Zugriffsfiltern. Private Vektoren anderer Nutzer rutschen gar nicht erst in die Rank-Metriken.
