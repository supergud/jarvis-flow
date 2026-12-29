<div style="overflow-x:auto">
    <table style="width:100%;text-align:left;font-size:.9rem">
        <thead><tr>
            @foreach(['時間','操作','操作者','範圍'] as $heading)
                <th style="padding:.6rem">{{ $heading }}</th>
            @endforeach
        </tr></thead>
        <tbody>
        @forelse($rows as $event)
            <tr style="border-top:1px solid #8883">
                @foreach(['At','Action','Actor','Scope'] as $field)
                    <td style="padding:.7rem;overflow-wrap:anywhere">{{ $event[$field] }}</td>
                @endforeach
            </tr>
        @empty
            <tr><td colspan="4" style="padding:1rem">尚無操作紀錄。</td></tr>
        @endforelse
        </tbody>
    </table>
</div>
