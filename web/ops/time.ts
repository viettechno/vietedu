import { moment } from '../src/lib/dates'

export const showMoment = (time: string) => moment.format(new Date(time))
