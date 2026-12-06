# S085 consistency analysis

T002 implements FR-001 and FR-002. T003 covers FR-003 and the publication boundary in FR-004. T004 connects the work and citation paths required by FR-005. T005 tests all requirements through the installed operation and controlled provider. T006 verifies the portable schema and both catalog engines. T007 captures the delivery evidence.

The chosen route uses a new versioned contract because the published extraction schema declares a closed adapter enumeration. The versioned catalog migration preserves already accepted extractions and enables portable in-progress state. Using work status or settings as checkpoint storage was rejected because those structures are progress metadata or retained history, with different retry and retention rules.

A committed chunk has one durable result. An interrupted transport request can have an unknown provider outcome. Reservation accounts for that case without assuming that a retry can suppress a request whose result never reached accepted local authority.
