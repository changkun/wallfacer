// What the server says about the organizations that a computer has joined, and those at latere.ai.
import type { OrganizationAtLatere, OrganizationHere, OrganizationsHere } from '../src/api/types';

export const anOrganization = (over: Partial<OrganizationHere> = {}): OrganizationHere => ({
  id: 'https://team.example.com/acme', name: 'Acme', server: 'https://team.example.com', person_id: 'ada', person: 'Ada', computer: 'laptop', state: 'connected', ...over,
});
export const chess = (over: Partial<OrganizationHere> = {}) => anOrganization({ id: 'https://chess.example.com/club', name: 'Chess club', server: 'https://chess.example.com', ...over });

export const atLatere = (over: Partial<OrganizationAtLatere> = {}): OrganizationAtLatere => ({ id: 'latere:o-1', name: 'Design Studio', member: true, ...over });

/** A server for comments has those of the workspace that is open in the tests. */
export const joined = (organizations: OrganizationHere[] = [anOrganization()], over: Partial<OrganizationsHere> = {}): OrganizationsHere => ({
  on: true, organizations, latere: [], comments_in: over.comments ? ['one'] : [], computer: 'laptop', ...over,
});
