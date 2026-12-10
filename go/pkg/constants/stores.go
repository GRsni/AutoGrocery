package constants

const CARREFOUR = "CARREFOUR"
const DIA = "DIA"
const MERCADONA = "MERCADONA"
const ALCAMPO = "ALCAMPO"
const RODAL_CASH = "RODAL CASH"
const SUPER_CARMELA = "SUPER CARMELA"
const CHINO = "CHINO"
const CARNICERIA = "CARNICERIA"
const FRUTERIA = "FRUTERÍA"
const ALDI = "ALDI"

var OCRStores = []string{RODAL_CASH, ALCAMPO, SUPER_CARMELA, CARNICERIA, ALDI}
var DigitalStores = []string{MERCADONA, DIA, CARREFOUR}
var AllStores = append(OCRStores, DigitalStores...)

const TicketDateFormat = "02/01/2006"
const GmailTicketDateFormat = "02/01/06"
