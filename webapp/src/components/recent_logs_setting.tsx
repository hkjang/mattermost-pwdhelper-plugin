import React, {useEffect, useState} from 'react';

const RecentLogsSetting = () => {
    const [logs, setLogs] = useState<string[]>([]);
    const [loading, setLoading] = useState(false);
    const [error, setError] = useState('');

    const fetchLogs = async () => {
        setLoading(true);
        setError('');
        try {
            const response = await fetch('/plugins/com.mattermost.pwdhelper/api/v1/recent-logs');
            if (!response.ok) {
                throw new Error('Failed to fetch logs: ' + response.statusText);
            }
            const data = await response.json();
            setLogs(data || []);
        } catch (e: any) {
            setError(e.message);
        } finally {
            setLoading(false);
        }
    };

    useEffect(() => {
        fetchLogs();
    }, []);

    return (
        <div className="form-group">
            <div className="col-sm-offset-4 col-sm-8">
                <div className="help-text" style={{marginBottom: '10px'}}>
                    Check the recent matched lines from the server log to verify if it is successfully capturing the desired events.
                </div>
                <button 
                    className='btn btn-default' 
                    type='button' 
                    onClick={fetchLogs} 
                    disabled={loading} 
                    style={{marginBottom: '10px'}}
                >
                    {loading ? 'Refreshing...' : 'Refresh Logs'}
                </button>
                {error && <div style={{color: 'red', marginBottom: '10px'}}>{error}</div>}
                <div style={{
                    background: '#1e1e1e',
                    color: '#d4d4d4',
                    padding: '10px',
                    borderRadius: '4px',
                    maxHeight: '300px',
                    overflowY: 'auto',
                    fontFamily: 'monospace',
                    fontSize: '12px',
                    whiteSpace: 'pre-wrap',
                    wordBreak: 'break-all',
                    width: '100%',
                    boxSizing: 'border-box'
                }}>
                    {logs.length === 0 ? (
                        <span style={{color: '#808080'}}>No recent logs found. Note: Buffer clears on plugin restart.</span>
                    ) : (
                        logs.map((log, index) => (
                            <div key={index} style={{borderBottom: '1px solid #333', paddingBottom: '4px', marginBottom: '4px'}}>
                                {log}
                            </div>
                        ))
                    )}
                </div>
            </div>
        </div>
    );
};

export default RecentLogsSetting;
