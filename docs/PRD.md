# Product Requirements Document: DataBlock (Federated Edition)

## 1. Executive Summary
DataBlock is a decentralized, self-hosted cloud storage system designed to give users absolute control over their data. It decouples **Content Storage** from **Organization (Node Trees)**, allowing for high-performance navigation and a "Personal Tree" model where every user's view of the world is unique. This federated edition extends these principles across independent instances, enabling real-time collaboration without sacrificing data sovereignty.

## 2. Core Principles
- **Personal Sovereignty:** Navigation and naming are local to the user; renaming a shared file does not affect the owner.
- **Lazy Federation:** Remote data is discovered only when traversed; no eager copying of entire directory structures.
- **Owner-Centric Workspace:** Content created in a shared folder belongs to the folder's owner, ensuring structural integrity.
- **Content-Addressed Storage:** Files are stored as immutable blobs identified by SHA-256 hashes for built-in deduplication.

## 3. Functional Requirements

### 3.1 Federated Sharing & Handshake
- **Identity:** Users are identified via global handles (e.g., `alice@instance-a.com`).
- **Remote Pointers:** Sharing with a remote user creates a node in their tree with a `remote_instance_url` and `remote_node_id`.
- **Protocol:** The system uses a secure API handshake to verify permissions and exchange metadata.

### 3.2 Live Collaboration (Remote Hosting)
- **Live Sync:** Users can edit remote files in real-time. DataBlock integrates with CRDT/OT engines (e.g., Yjs) to handle concurrent edits.
- **Remote PUT:** Modifications made by a collaborator are pushed to the owner’s instance. The owner’s instance generates the new **Blob** and updates the master node.
- **Attribution:** All modifications must track `contributed_by` metadata to identify the author within the owner's workspace.

### 3.3 "Detach & Adopt" (Local Copy)
- **Promotion to Local:** Users may choose to "Create Local Copy" of any federated resource.
- **Workflow:**
    1. The instance recursively downloads all associated **Blobs** from the remote source.
    2. A new local node tree is constructed, pointing to local `content_refs`.
    3. The link to the original instance is severed, creating a private, independent version.

## 4. Technical Specifications

### 4.1 Data Model (Node Layer)
| Field | Type | Description |
|---|---|---|
| `id` | UUID | Primary Key |
| `user_id` | UUID | Local user who owns this view |
| `name` | String | Local display name |
| `content_ref` | Hash | Pointer to local blob or remote identifier |
| `remote_instance`| URL | (Optional) URL of the grantor's instance |
| `ancestors` | int[] | Local path for $O(1)$ permission resolution |

### 4.2 Permission Resolution
- **Folding Logic:** Permissions are resolved by traversing the `ancestors` array locally and applying `direct_rules`.
- **Federated Ceiling:** For remote nodes, the local effective permission is capped by the permission level granted by the remote owner.

## 5. Protocol Stack
1. **WebDAV Layer:** Client compatibility for desktop and mobile apps.
2. **Node Layer:** Manages trees, ancestry, and sharing rules.
3. **Federation Layer:** Handles cross-instance signaling and remote data proxying.
4. **Content Store:** Manages physical blob storage and reference counting.

## 6. User Experience & Flows
- **Sharing:** User A grants `edit` access to User B. User B sees a new folder in their tree and can rename it without User A knowing.
- **Conflict Handling:** Concurrent edits trigger a `409 Conflict` if the base `content_ref` has changed, allowing the user to branch or merge.
- **Revocation:** If User A revokes access, User B's remote nodes are invalidated immediately. Only "Detached" local copies persist.