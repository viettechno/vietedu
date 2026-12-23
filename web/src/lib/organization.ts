import { useOutletContext } from 'react-router-dom'
import type { Membership } from '../api/client'

/** The organization of the page, for pages inside OrganizationLayout. */
export const useOrganization = () => useOutletContext<Membership>()
