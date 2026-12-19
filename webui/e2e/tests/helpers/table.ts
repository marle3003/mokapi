import { Locator } from "@playwright/test";

export async function getCellByColumnName(table: Locator, columnName: string, row?: Locator | undefined): Promise<Locator> {
    const headerIndex = await table.getByRole('columnheader', { name: columnName, exact: true})
        .evaluate(header => {
            const headers = Array.from(header.closest('tr').querySelectorAll('th'));
            // Return 1-based index for nth-child CSS selector
            return headers.indexOf(header as HTMLTableCellElement) + 1;
        });

    if (!row) {
        row = table.locator('tbody tr')
    }
    
    return row.locator(`td:nth-child(${headerIndex})`);
}

export async function getCellByName(table: Locator, columnName: string, row: Locator): Promise<Locator> {
    const headers = table.getByRole('columnheader');
    const colIndex = await headers.allInnerTexts().then(texts => texts.indexOf(columnName));

    return row.getByRole('cell').nth(colIndex);
}

// Number of lines the operation badges of a cell take, counted from the distinct rounded y positions.
// Measured in one evaluate, so a layout shift between two badges can't split a line.
export async function badgeLineCount(cell: Locator): Promise<number> {
    return cell.evaluate(element => new Set(
        Array.from(element.querySelectorAll('.badge.operation'))
            .map(badge => Math.round(badge.getBoundingClientRect().y))
    ).size);
}

// A cell is single-line when it is no higher than a cell of the same row that never wraps (e.g. Req / Err).
export async function isSingleLine(cell: Locator, reference: Locator): Promise<boolean> {
    const cellBox = await cell.boundingBox();
    const referenceBox = await reference.boundingBox();
    return Math.round(cellBox!.height) <= Math.round(referenceBox!.height);
}
