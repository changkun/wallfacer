// What the server says about the organizations that a computer has joined.
import type { OrganizationHere, OrganizationsHere } from '../src/api/types';

export const anOrganization = (over: Partial<OrganizationHere> = {}): OrganizationHere => ({
  id: 'https://team.example.com/acme', name: 'Acme', server: 'https://team.example.com', person_id: 'ada', person: 'Ada', computer: 'laptop', state: 'connected', ...over,
});
export const chess = (over: Partial<OrganizationHere> = {}) => anOrganization({ id: 'https://chess.example.com/club', name: 'Chess club', server: 'https://chess.example.com', ...over });

export const joined = (organizations: OrganizationHere[] = [anOrganization()], over: Partial<OrganizationsHere> = {}): OrganizationsHere => ({
  on: true, organizations, computer: 'laptop', ...over,
});
