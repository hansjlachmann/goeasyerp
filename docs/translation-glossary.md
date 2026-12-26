# Translation glossary (term base)

The agreed word for each central term of GoEasyERP in every language, so that all texts —
table and field captions, pages, actions, reports, messages and errors — use the same words.
Translators of `translations/<language>/*.yaml` (and of an app's texts) use it; a new central
term is added here first.

- **en-US** is the source. **nb-NO** and **da-DK** are the words the texts use today (taken from
  `translations/`; where the texts use two words today, the one listed is the one to use).
- **de-DE** and **sv-SE** are **proposals**: they are the ordinary accounting and business words of
  each country, our own wording. Each is checked against the source named in its row before the
  German and Swedish texts are written; the column *Source* says where to check it.
- Status: draft of 2026-12-26 — de-DE and sv-SE to be reviewed by native speakers with accounting
  knowledge.

## Sources

| Code | Source |
|---|---|
| HGB | Handelsgesetzbuch (German Commercial Code: bookkeeping, financial statements) — gesetze-im-internet.de |
| AO | Abgabenordnung (German Fiscal Code: records, retention) — gesetze-im-internet.de |
| UStG | Umsatzsteuergesetz (German VAT Act) — gesetze-im-internet.de |
| BMF | Bundesministerium der Finanzen / Bundeszentralamt für Steuern (forms and guidance: VAT return, EC sales list) |
| BFL | Bokföringslag (1999:1078) (Swedish Bookkeeping Act) — riksdagen.se |
| ÅRL | Årsredovisningslag (1995:1554) (Swedish Annual Accounts Act) — riksdagen.se |
| ML | Mervärdesskattelag (2023:200) (Swedish VAT Act) — riksdagen.se |
| SKV | Skatteverket (Swedish Tax Agency: forms and guidance, VAT return, EC sales list) |
| BAS | The BAS chart of accounts (bas.se) — terms only, not its account texts |
| RTB | Rikstermbanken (Swedish national term bank) — rikstermbanken.se |
| IATE | IATE, the EU's multilingual term base — iate.europa.eu |
| – | Everyday word; no special source needed |

## Writing rules

- **German**: nouns start with a capital letter; compounds are written as one word
  (*Buchungsdatum*) or with a hyphen after an abbreviation (*USt.-Betrag*); "No." is **Nr.**
  (*Debitornr.*); the formal address **Sie** in messages; amounts in local currency **(MW)**
  (Mandantenwährung) — to be confirmed in the review.
- **Swedish**: captions in sentence case like nb-NO/da-DK (*Bokföringsdatum*, *Externt dokumentnr*);
  "No." is **nr** without a full stop, joined to the word (*Kundnr*, *Löpnr*); the address **du** in
  messages; amounts in local currency **(SEK)** as nb-NO writes (NOK) — or **(BV)** (basvaluta), to
  be decided in the review.
- Keep the length of a caption close to the English one: list columns and report headings are
  narrow. Use the abbreviations listed here (*Nr.*, *nr*, *Ant.*, *Bel.*) rather than new ones.
- **Swedish: Redovisning** (decided by the project owner, 2026-12-26). The general ledger is
  **Redovisning**, and its terms start with it where nb-NO/da-DK start with *Finans*:
  *Redovisningskonto*, *Redovisningstransaktion*, *Redovisningsjournal*, *Redovisningsbudget*.
  Not *Huvudbok*/*Huvudbokskonto* and not *Finans*.
- Placeholders `%1`, `%2` stay as they are, in the order the sentence needs.

## General

| en-US | nb-NO | da-DK | de-DE | sv-SE | Source | Note |
|---|---|---|---|---|---|---|
| Code | Kode | Kode | Code | Kod | – | |
| Name | Navn | Navn | Name | Namn | – | |
| Description | Beskrivelse | Beskrivelse | Beschreibung | Beskrivning | – | |
| Address | Adresse | Adresse | Adresse | Adress | – | |
| Post Code | Postnr. | Postnr. | PLZ | Postnr | – | de: Postleitzahl in full where there is room |
| City | Poststed | By | Ort | Ort | – | |
| Country/Region | Land/region | Land/område | Land/Region | Land/region | – | |
| Contact | Kontakt | Kontakt | Kontakt | Kontakt | – | |
| Phone No. | Telefonnr. | Telefonnr. | Telefonnr. | Telefonnr | – | |
| Language Code | Språkkode | Sprogkode | Sprachcode | Språkkod | – | |
| Currency | Valuta | Valuta | Währung | Valuta | IATE | |
| Currency Code | Valutakode | Valutakode | Währungscode | Valutakod | – | |
| Exchange Rate | Valutakurs | Valutakurs | Wechselkurs | Växelkurs | IATE | |
| Company | Selskap | Virksomhed | Mandant | Företag | – | de: *Unternehmen* in running text; *Mandant* for the company of the program |
| User | Bruker | Bruger | Benutzer | Användare | – | |
| Comment | Merknad | Bemærkning | Bemerkung | Kommentar | – | |
| Setup | Oppsett | Opsætning | Einrichtung | Inställningar | – | |
| Blocked | Sperret | Spærret | Gesperrt | Spärrad | – | |
| Status | Status | Status | Status | Status | – | |
| Open | Åpen | Åben | Offen | Öppen | – | of an entry: not fully applied |
| Closed | Lukket | Lukket | Geschlossen | Stängd | – | |
| Starting Date | Startdato | Startdato | Startdatum | Startdatum | – | |
| Ending Date | Sluttdato | Slutdato | Enddatum | Slutdatum | – | |
| Date Filter | Datofilter | Datofilter | Datumsfilter | Datumfilter | – | |
| Fiscal Year | Regnskapsår | Regnskabsår | Geschäftsjahr | Räkenskapsår | HGB / BFL | |
| Accounting Period | Regnskapsperiode | Regnskabsperiode | Buchungsperiode | Redovisningsperiod | IATE | |
| Work Date | Arbeidsdato | Arbejdsdato | Arbeitsdatum | Arbetsdatum | – | |
| No. Series | Nummerserie | Nummerserie | Nummernserie | Nummerserie | – | |
| Reason Code | Årsakskode | Årsagskode | Ursachencode | Orsakskod | – | |
| Source Code | Kildekode | Kildespor | Herkunftscode | Källkod | – | da uses two words today; *Kildespor* is the one to keep |
| Dimension | Dimensjon | Dimension | Dimension | Dimension | – | Dimension 1 / 2 keep the company's own names |
| Job Queue | Jobbkø | Jobkø | Aufgabenwarteschlange | Jobbkö | – | |
| Job Queue Entry | Jobbkøpost | Jobkøpost | Warteschlangenposten | Jobbköpost | – | |
| Routine | Rutine | Rutine | Routine | Rutin | – | the object type users see |
| Report | Rapport | Rapport | Bericht | Rapport | – | |
| Page | Side | Side | Seite | Sida | – | |
| Role | Rolle | Rolle | Rolle | Roll | – | |
| Permission | Tillatelse | Tilladelse | Berechtigung | Behörighet | – | |
| Change Log | Endringslogg | Ændringslog | Änderungsprotokoll | Ändringslogg | – | |
| Navigate | Naviger | Naviger | Navigieren | Navigera | – | |
| Filter | Filter | Filter | Filter | Filter | – | |
| Print | Skriv ut | Udskriv | Drucken | Skriv ut | – | |

## General ledger

| en-US | nb-NO | da-DK | de-DE | sv-SE | Source | Note |
|---|---|---|---|---|---|---|
| General Ledger | Finans | Finans | Finanzbuchhaltung | Redovisning | HGB / BFL | sv: the word for the module and the first part of its terms (see Writing rules) |
| G/L Account | Finanskonto | Finanskonto | Sachkonto | Redovisningskonto | HGB / BAS | |
| Chart of Accounts | Kontoplan | Kontoplan | Kontenplan | Kontoplan | HGB / BAS | |
| G/L Entry | Finanspost | Finanspost | Sachposten | Redovisningstransaktion | BFL | |
| G/L Register | Finansjournal | Finansjournal | Buchungsjournal | Redovisningsregister | BFL | |
| Posting Date | Bokføringsdato | Bogføringsdato | Buchungsdatum | Bokföringsdatum | HGB / BFL | |
| Document Date | Bilagsdato | Bilagsdato | Belegdatum | Verifikationsdatum | AO / BFL | sv: BFL's *verifikation* is the voucher |
| Document No. | Bilagsnr. | Bilagsnr. | Belegnr. | Verifikationsnr | AO / BFL | |
| Document Type | Bilagstype | Bilagstype | Belegart | Verifikationstyp | – | |
| External Document No. | Eksternt bilagsnr. | Eksternt bilagsnr. | Externe Belegnr. | Externt verifikationsnr | – | |
| Entry No. | Løpenr. | Løbenr. | Lfd. Nr. | Löpnr | – | |
| Amount | Beløp | Beløb | Betrag | Belopp | – | |
| Debit Amount | Debetbeløp | Debetbeløb | Sollbetrag | Debetbelopp | HGB / BAS | |
| Credit Amount | Kreditbeløp | Kreditbeløb | Habenbetrag | Kreditbelopp | HGB / BAS | |
| Balance | Saldo | Saldo | Saldo | Saldo | – | |
| Net Change | Bevegelse | Bevægelse | Bewegung | Förändring | – | de: *Saldo der Periode* in reports where clearer |
| Balance at Date | Saldo til dato | Saldo til dato | Saldo zum Datum | Saldo per datum | – | |
| Account No. | Kontonr. | Kontonr. | Kontonr. | Kontonr | – | |
| Account Type | Kontotype | Kontotype | Kontoart | Kontotyp | – | |
| Bal. Account No. | Motkontonr. | Modkontonr. | Gegenkontonr. | Motkontonr | HGB | |
| Income Statement | Resultatregnskap | Resultatopgørelse | Gewinn- und Verlustrechnung (GuV) | Resultaträkning | HGB § 275 / ÅRL | |
| Balance Sheet | Balanse | Balance | Bilanz | Balansräkning | HGB § 266 / ÅRL | |
| Posting | Bokføring | Bogføring | Buchung | Bokföring | HGB / BFL | nb uses *Postering* in two texts; *Bokføring* is the one to keep |
| Post (action) | Bokfør | Bogfør | Buchen | Bokför | – | |
| Preview Posting | Forhåndsvis bokføring | Vis bogføring | Buchungsvorschau | Förhandsgranska bokföring | – | |
| General Journal | Finanskladd | Finanskladde | Fibu Buch.-Blatt | Redovisningsjournal | – | de: *Buchungsblatt* is the journal in general |
| Journal Template | Kladdemal | Kladdeskabelon | Buch.-Blattvorlage | Journalmall | – | |
| Journal Batch | Kladdenavn | Kladdenavn | Buch.-Blattname | Journalnamn | – | |
| Recurring Journal | Gjentakende kladd | Gentagelseskladde | Wiederk. Buch.-Blatt | Periodisk journal | – | nb/da: not in the texts yet |
| Allocation | Fordeling | Fordeling | Verteilung | Fördelning | – | |
| G/L Budget | Finansbudsjett | Finansbudget | Sachkontenbudget | Redovisningsbudget | – | |
| Account Schedule | Kontoskjema | Kontoskema | Kontenschema | Kontoschema | – | |
| Closing Date | Avslutningsdato | Ultimodato | Abschlussdatum | Bokslutsdatum | HGB / BFL | the closing day of a fiscal year |
| Close Income Statement | Avslutt resultatregnskap | Luk resultatopgørelse | GuV abschließen | Stäng resultaträkning | – | |
| Consolidation | Konsolidering | Konsolidering | Konsolidierung | Koncernredovisning | HGB § 290 / ÅRL | |
| Additional Reporting Currency | Tilleggsrapporteringsvaluta | Ekstra rapporteringsvaluta | Berichtswährung | Rapporteringsvaluta | – | |
| Gen. Bus. Posting Group | Bokføringsgruppe - forretning | Virksomhedsbogføringsgruppe | Geschäftsbuchungsgruppe | Affärsbokföringsgrupp | – | nb uses two words today |
| Gen. Prod. Posting Group | Produktbokføringsgruppe | Produktbogføringsgruppe | Produktbuchungsgruppe | Produktbokföringsgrupp | – | |
| General Posting Setup | Bokføringsoppsett | Bogføringsopsætning | Buchungsmatrix | Bokföringsinställningar | – | |

## Tax

GoEasyERP calls value added tax and sales tax "Tax" in English; each language uses its VAT word
for it.

| en-US | nb-NO | da-DK | de-DE | sv-SE | Source | Note |
|---|---|---|---|---|---|---|
| Tax (value added tax) | Merverdiavgift (mva.) | Moms | Umsatzsteuer (USt.) | Mervärdesskatt (moms) | UStG / ML | de: *MwSt.* on printed invoices is common, *USt.* in the books |
| Tax Amount | Mva.-beløp | Momsbeløb | USt.-Betrag | Momsbelopp | UStG / ML | nb and da use two words today |
| Tax % | Mva. % | Moms % | USt. % | Moms % | UStG / ML | |
| Tax Base | Avgiftsgrunnlag | Afgiftsgrundlag | Bemessungsgrundlage | Beskattningsunderlag | UStG § 10 / ML | |
| Tax Registration No. | Organisasjonsnr. | SE/CVR-nr. | USt-IdNr. | Momsregistreringsnr | UStG § 27a / SKV | |
| Tax Statement | Avgiftsoppgave | Momsangivelse | Umsatzsteuer-Voranmeldung | Momsdeklaration | BMF / SKV | |
| Tax Settlement | Mva.-oppgjør | Momsafregning | USt.-Abrechnung | Momsavräkning | BMF / SKV | |
| Tax Bus. Posting Group | Mva.-bokføringsgruppe - forretning | Momsvirksomhedsbogf.gruppe | USt.-Geschäftsbuchungsgruppe | Momsaffärsbokföringsgrupp | – | |
| Tax Prod. Posting Group | Mva.-bokføringsgruppe - produkt | Momsproduktbogf.gruppe | USt.-Produktbuchungsgruppe | Momsproduktbokföringsgrupp | – | |
| Reverse Charge | Omvendt avgiftsplikt | Omvendt betalingspligt | Steuerschuldnerschaft des Leistungsempfängers | Omvänd betalningsskyldighet | UStG § 13b / ML | de: *Reverse-Charge* in short captions |
| EU 3-Party Trade | EU-trekantshandel | EU-trekantshandel | Innergem. Dreiecksgeschäft | Trepartshandel inom EU | UStG § 25b / ML | |
| VIES Declaration (EC sales list) | VIES-oppgave | VIES-angivelse | Zusammenfassende Meldung | Periodisk sammanställning | BMF / SKV | |
| Intrastat | Intrastat | Intrastat | Intrastat | Intrastat | IATE | |
| Sales Tax (US) | Salgsavgift | Salgsafgift | Verkaufssteuer | Försäljningsskatt | IATE | not used in DE/SE; kept for the North American tax areas |
| Tax Area | Mva.-område | Momsområde | Steuergebiet | Skatteområde | – | |
| Tax Liable | Mva.-pliktig | Momspligtig | Steuerpflichtig | Momspliktig | UStG / ML | nb and da use two words today |
| Unrealized Tax | Urealisert mva. | Urealiseret moms | Nicht realisierte USt. | Orealiserad moms | – | VAT due on payment (cash accounting) |
| Amount Including Tax | Beløp inkl. mva. | Beløb inkl. moms | Betrag inkl. USt. | Belopp inkl. moms | – | |

## Sales and receivables

| en-US | nb-NO | da-DK | de-DE | sv-SE | Source | Note |
|---|---|---|---|---|---|---|
| Customer | Kunde | Debitor | Debitor | Kund | HGB / BAS | de: *Kunde* in running text |
| Customer No. | Kundenr. | Debitornr. | Debitornr. | Kundnr | – | |
| Sell-to Customer No. | Salg til-kundenr. | Kundenr. | Verk. an Deb.-Nr. | Kundnr (köpare) | – | |
| Bill-to Customer No. | Faktura til-kundenr. | Faktureringskundenr. | Rech. an Deb.-Nr. | Fakturakundnr | – | |
| Ship-to Address | Leveringsadresse | Leveringsadresse | Lieferadresse | Leveransadress | – | |
| Customer Posting Group | Kundebokføringsgruppe | Debitorbogføringsgruppe | Debitorenbuchungsgruppe | Kundbokföringsgrupp | – | |
| Customer Ledger Entry | Kundepost | Debitorpost | Debitorenposten | Kundreskontratransaktion | BAS | sv: *kundreskontra* is the customer ledger |
| Sales Quote | Salgstilbud | Salgstilbud | Verkaufsangebot | Försäljningsoffert | – | |
| Sales Order | Salgsordre | Salgsordre | Verkaufsauftrag | Försäljningsorder | – | |
| Blanket Sales Order | Rammesalgsordre | Rammesalgsordre | Verkaufsrahmenauftrag | Ramavtalsorder | – | |
| Sales Invoice | Salgsfaktura | Salgsfaktura | Verkaufsrechnung | Försäljningsfaktura | UStG § 14 / ML | |
| Sales Credit Memo | Salgskreditnota | Salgskreditnota | Verkaufsgutschrift | Försäljningskreditnota | – | de: *Rechnungskorrektur* is the legal term for a corrected invoice |
| Sales Shipment | Salgsleveranse | Salgsleverance | Verkaufslieferung | Försäljningsleverans | – | |
| Salesperson/Purchaser | Selger/innkjøper | Sælger/indkøber | Verkäufer/Einkäufer | Säljare/inköpare | – | |
| Payment Terms | Betalingsbetingelser | Betalingsbetingelser | Zahlungsbedingungen | Betalningsvillkor | – | |
| Payment Method | Betalingsmåte | Betalingsform | Zahlungsform | Betalningssätt | – | |
| Due Date | Forfallsdato | Forfaldsdato | Fälligkeitsdatum | Förfallodatum | – | |
| Payment Discount % | Kontantrabatt % | Kontantrabat % | Skonto % | Kassarabatt % | – | |
| Pmt. Discount Date | Kontantrabattdato | Kontantrabatdato | Skontodatum | Kassarabattdatum | – | |
| Credit Limit (LCY) | Kredittgrense (NOK) | Kreditmaksimum (RV) | Kreditlimit (MW) | Kreditgräns (SEK) | – | see Writing rules for the local currency |
| Reminder | Purring | Rykker | Mahnung | Betalningspåminnelse | – | sv: *Påminnelse* in short captions |
| Finance Charge Memo | Rentenota | Rentenota | Zinsrechnung | Räntefaktura | – | |
| Finance Charge Terms | Rentebetingelser | Rentebetingelser | Zinskonditionen | Räntevillkor | – | |
| Unit Price | Enhetspris | Enhedspris | VK-Preis | À-pris | – | de: *Verkaufspreis* in full where there is room |
| Line Discount % | Linjerabatt % | Linjerabat % | Zeilenrabatt % | Radrabatt % | – | |
| Invoice Discount | Fakturarabatt | Fakturarabat | Rechnungsrabatt | Fakturarabatt | – | |
| Remaining Amount | Restbeløp | Restbeløb | Restbetrag | Restbelopp | – | |
| Apply Entries | Utlign poster | Udlign poster | Posten ausgleichen | Utjämna transaktioner | – | the application of payments to invoices |
| Applies-to Doc. No. | Utlignes mot-bilagsnr. | Udligningsbilagsnr. | Ausgleich mit Belegnr. | Utjämnas mot verifikationsnr | – | |
| Unapply Entries | Opphev utligning | Annullér udligning | Ausgleich aufheben | Ångra utjämning | – | |
| Shipment Method | Leveringsmåte | Leveringsform | Lieferbedingung | Leveransvillkor | – | Incoterms-like terms |
| Shipping Agent | Speditør | Speditør | Zusteller | Speditör | – | |

## Purchases and payables

| en-US | nb-NO | da-DK | de-DE | sv-SE | Source | Note |
|---|---|---|---|---|---|---|
| Vendor | Leverandør | Kreditor | Kreditor | Leverantör | HGB / BAS | de: *Lieferant* in running text |
| Vendor No. | Leverandørnr. | Kreditornr. | Kreditornr. | Leverantörsnr | – | |
| Buy-from Vendor No. | Kjøp fra-leverandørnr. | Leverandørnr. | Eink. von Kred.-Nr. | Leverantörsnr (säljare) | – | |
| Pay-to Vendor No. | Betal til-leverandørnr. | Faktureringsleverandørnr. | Zahlung an Kred.-Nr. | Betalningsmottagarnr | – | |
| Vendor Posting Group | Leverandørbokføringsgruppe | Kreditorbogføringsgruppe | Kreditorenbuchungsgruppe | Leverantörsbokföringsgrupp | – | |
| Vendor Ledger Entry | Leverandørpost | Kreditorpost | Kreditorenposten | Leverantörsreskontratransaktion | BAS | |
| Purchase Order | Innkjøpsordre | Købsordre | Bestellung | Inköpsorder | – | nb uses two words today |
| Purchase Invoice | Innkjøpsfaktura | Købsfaktura | Einkaufsrechnung | Leverantörsfaktura | – | nb uses two words today |
| Purchase Credit Memo | Innkjøpskreditnota | Købskreditnota | Einkaufsgutschrift | Leverantörskreditnota | – | |
| Purchase Receipt | Innkjøpsmottak | Købsmodtagelse | Einkaufslieferung | Inleverans | – | |
| Direct Unit Cost | Direkte enhetskost | Købspris | EK-Preis | Inköpspris | – | |
| Requisition Worksheet | Innkjøpsforslag | Indkøbskladde | Bestellvorschlag | Inköpsförslag | – | |
| Drop Shipment | Direktelevering | Direkte levering | Direktlieferung | Direktleverans | – | |

## Items and inventory

| en-US | nb-NO | da-DK | de-DE | sv-SE | Source | Note |
|---|---|---|---|---|---|---|
| Item | Vare | Vare | Artikel | Artikel | – | |
| Item No. | Varenr. | Varenr. | Artikelnr. | Artikelnr | – | |
| Item Ledger Entry | Varepost | Varepost | Artikelposten | Artikeltransaktion | – | |
| Inventory | Lager | Lager | Lagerbestand | Lager | HGB / BAS | sv: *Varulager* in accounting texts |
| Unit of Measure | Enhet | Enhed | Einheit | Enhet | – | |
| Base Unit of Measure | Basisenhet | Basisenhed | Basiseinheit | Basenhet | – | |
| Quantity | Antall | Antal | Menge | Antal | – | short: de *Menge*, sv *Ant.* |
| Qty. to Ship | Antall å levere | Lever (antal) | Zu liefern | Att leverera | – | |
| Qty. to Receive | Antall å motta | Modtag (antal) | Zu empfangen | Att ta emot | – | |
| Qty. to Invoice | Antall å fakturere | Fakturer (antal) | Zu fakturieren | Att fakturera | – | |
| Unit Cost | Enhetskost | Kostpris | Einstandspreis | Kostpris | HGB § 255 | de: *Anschaffungskosten* is the legal term for the cost of an asset |
| Standard Cost | Standardkost | Standardkostpris | Standardkosten | Standardkostnad | – | |
| Costing Method | Kostmetode | Kostmetode | Lagerabgangsmethode | Värderingsmetod | HGB § 256 / ÅRL | FIFO, LIFO, average |
| Location | Lokasjon | Lokation | Lagerort | Lagerställe | – | |
| Bin | Hylle | Placering | Lagerplatz | Lagerplats | – | |
| Transfer Order | Overføringsordre | Overflytningsordre | Umlagerungsauftrag | Överföringsorder | – | nb/da: not in the texts yet |
| Phys. Inventory | Opptelling | Optælling | Inventur | Inventering | HGB § 240 / BFL | |
| Item Journal | Varekladd | Varekladde | Artikel Buch.-Blatt | Artikeljournal | – | |
| Revaluation | Omvurdering | Regulering | Neubewertung | Omvärdering | – | nb/da: not in the texts yet |
| Adjust Cost - Item Entries | Juster kost - vareposter | Juster kostpris - vareposter | Lagerwerte regulieren | Justera kostnad – artikeltransaktioner | – | nb and da use two words today |
| Inventory Posting Group | Lagerbokføringsgruppe | Lagerbogføringsgruppe | Lagerbuchungsgruppe | Lagerbokföringsgrupp | – | |
| Reservation | Reservasjon | Reservation | Reservierung | Reservation | – | |
| Serial No. | Serienr. | Serienr. | Seriennr. | Serienr | – | |
| Lot No. | Lotnr. | Lotnr. | Chargennr. | Batchnr | – | |
| Item Tracking | Varesporing | Varesporing | Artikelverfolgung | Artikelspårning | – | nb/da: not in the texts yet |
| Variant Code | Variantkode | Variantkode | Variantencode | Variantkod | – | |
| Bill of Materials | Stykkliste | Stykliste | Stückliste | Struktur | – | sv: *Stycklista* is also used |
| Gross Weight | Bruttovekt | Bruttovægt | Bruttogewicht | Bruttovikt | – | |
| Net Weight | Nettovekt | Nettovægt | Nettogewicht | Nettovikt | – | |

## Bank and payments

| en-US | nb-NO | da-DK | de-DE | sv-SE | Source | Note |
|---|---|---|---|---|---|---|
| Bank Account | Bankkonto | Bankkonto | Bankkonto | Bankkonto | – | |
| Bank Account Ledger Entry | Bankkontopost | Bankkontopost | Bankkontoposten | Banktransaktion | – | |
| Bank Account Reconciliation | Bankkontoavstemming | Bankkontoafstemning | Bankkontoabstimmung | Bankavstämning | – | |
| Statement No. | Kontoutdragsnr. | Kontoudtogsnr. | Kontoauszugsnr. | Kontoutdragsnr | – | nb uses two words today |
| Check | Sjekk | Check | Scheck | Check | – | |
| Payment Journal | Utbetalingskladd | Udbetalingskladde | Zahlungsausgangsbuch.-Blatt | Utbetalningsjournal | – | |
| Cash Receipt Journal | Innbetalingskladd | Indbetalingskladde | Zahlungseingangsbuch.-Blatt | Inbetalningsjournal | – | |

## Fixed assets

| en-US | nb-NO | da-DK | de-DE | sv-SE | Source | Note |
|---|---|---|---|---|---|---|
| Fixed Asset | Anleggsmiddel | Anlægsaktiv | Anlage | Anläggningstillgång | HGB § 247 / ÅRL | nb and da use two words today; de: *Anlagevermögen* is the group |
| Depreciation Book | Avskrivningsprofil | Afskrivningsprofil | AfA-Buch | Avskrivningsbok | – | |
| Depreciation | Avskrivning | Afskrivning | Abschreibung (AfA) | Avskrivning | HGB § 253 / ÅRL | de: *AfA* in short captions |
| Acquisition Cost | Anskaffelseskost | Anskaffelsespris | Anschaffungskosten | Anskaffningsvärde | HGB § 255 / ÅRL | |
| Book Value | Bokført verdi | Bogført værdi | Buchwert | Bokfört värde | HGB / ÅRL | |
| Disposal | Avhending | Afhændelse | Abgang | Avyttring | HGB / ÅRL | |
| Appreciation | Oppskrivning | Opskrivning | Zuschreibung | Uppskrivning | HGB § 253 / ÅRL | |
| Write-Down | Nedskrivning | Nedskrivning | Außerplanmäßige Abschreibung | Nedskrivning | HGB § 253 / ÅRL | de: *Sonder-AfA* in short captions |
| Salvage Value | Utrangeringsverdi | Scrapværdi | Restwert | Restvärde | – | |
| Depreciation Method | Avskrivningsmetode | Afskrivningsmetode | AfA-Methode | Avskrivningsmetod | – | |
| Straight-Line | Lineær | Lineær | Linear | Linjär | – | |
| Declining-Balance | Saldoavskrivning | Saldoafskrivning | Degressiv | Degressiv | – | |
| FA Class | Anleggsklasse | Anlægsklasse | Anlagenklasse | Tillgångsklass | – | |
| FA Posting Group | Anleggsbokføringsgruppe | Anlægsbogføringsgruppe | Anlagenbuchungsgruppe | Anläggningsbokföringsgrupp | – | |
| Main Asset | Hovedanlegg | Hovedanlæg | Hauptanlage | Huvudtillgång | – | |
| Insurance | Forsikring | Forsikring | Versicherung | Försäkring | – | |
| Maintenance | Vedlikehold | Vedligeholdelse | Wartung | Underhåll | – | |

## Resources and projects

| en-US | nb-NO | da-DK | de-DE | sv-SE | Source | Note |
|---|---|---|---|---|---|---|
| Resource | Ressurs | Ressource | Ressource | Resurs | – | |
| Resource Group | Ressursgruppe | Ressourcegruppe | Ressourcengruppe | Resursgrupp | – | |
| Capacity | Kapasitet | Kapacitet | Kapazität | Kapacitet | – | |
| Project | Prosjekt | Projekt | Projekt | Projekt | – | |
| Project Task | Prosjektoppgave | Projektopgave | Projektaufgabe | Projektaktivitet | – | nb/da: not in the texts yet |
| Usage | Forbruk | Forbrug | Verbrauch | Förbrukning | – | |
| Chargeable | Fakturerbar | Fakturerbar | Fakturierbar | Debiterbar | – | |
| Work in Process (WIP) | VIA | VIA | Unfertige Leistungen (WIP) | Pågående arbete | HGB § 266 / ÅRL / BAS | |
